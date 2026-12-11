import { useEffect, useState } from 'react';
import CatalogProductCard from '../components/common/CatalogProductCard.jsx';
import { listProducts } from '../api/products.js';
import { useCart } from '../state/CartContext.jsx';

// La página controla carga, éxito, catálogo vacío y fallo sin hacer HTTP desde las tarjetas.
export default function CatalogPage() {
  const [status, setStatus] = useState('loading');
  const [products, setProducts] = useState([]);
  const [attempt, setAttempt] = useState(0);
  const { refreshProducts } = useCart();

  useEffect(() => {
    const controller = new AbortController();
    let current = true;

    setStatus('loading');
    listProducts({ signal: controller.signal })
      .then((results) => {
        if (!current) return;
        setProducts(results);
        refreshProducts(results);
        setStatus('success');
      })
      .catch((error) => {
        if (!current || error.name === 'AbortError') return;
        setProducts([]);
        setStatus('error');
      });

    return () => {
      current = false;
      controller.abort();
    };
  }, [attempt, refreshProducts]);

  return (
    <section className="catalog-page" aria-labelledby="catalog-title">
      <div className="container">
        <nav className="catalog-breadcrumb" aria-label="Ruta de navegación">
          <a href="/">Inicio</a>
          <span aria-hidden="true">/</span>
          <span aria-current="page">Catálogo</span>
        </nav>

        <header className="catalog-heading">
          <p className="eyebrow"><span className="eyebrow__dot" /> surtiSur</p>
          <h1 id="catalog-title">Catálogo</h1>
          <p>Encuentra lo que necesitas para tus apuntes, ideas y proyectos.</p>
        </header>

        {status === 'loading' && (
          <div className="catalog-state" role="status" aria-live="polite">
            <span className="spinner-border catalog-spinner" aria-hidden="true" />
            <span>Cargando catálogo…</span>
          </div>
        )}

        {status === 'error' && (
          <div className="catalog-state catalog-state--error" role="alert">
            <span className="catalog-state__symbol" aria-hidden="true">!</span>
            <h2>No pudimos cargar el catálogo</h2>
            <p>Revisa tu conexión e inténtalo de nuevo.</p>
            <button className="catalog-retry" type="button" onClick={() => setAttempt((value) => value + 1)}>
              Volver a intentar
            </button>
          </div>
        )}

        {status === 'success' && products.length === 0 && (
          <div className="catalog-state catalog-state--empty" role="status" aria-live="polite">
            <span className="catalog-state__symbol" aria-hidden="true">✳</span>
            <h2>Todavía no hay productos disponibles</h2>
            <p>Vuelve pronto para descubrir las novedades de surtiSur.</p>
          </div>
        )}

        {status === 'success' && products.length > 0 && (
          <>
            <p className="catalog-count" aria-live="polite">{products.length} {products.length === 1 ? 'producto' : 'productos'}</p>
            <div className="product-grid">
              {products.map((product, index) => (
                <CatalogProductCard product={product} index={index} key={product.id} />
              ))}
            </div>
          </>
        )}
      </div>
    </section>
  );
}
