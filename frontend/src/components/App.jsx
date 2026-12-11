import SiteFooter from './layout/SiteFooter.jsx';
import SiteHeader from './layout/SiteHeader.jsx';
import HomePage from '../pages/HomePage.jsx';
import CatalogPage from '../pages/CatalogPage.jsx';
import CartPage from '../pages/CartPage.jsx';
import { CartProvider } from '../state/CartContext.jsx';

export default function App() {
  const path = window.location.pathname.replace(/\/+$/, '');
  const isCatalogPage = path === '/catalogo';
  const isCartPage = path === '/carrito';

  return (
    <CartProvider>
      <div className="app-shell">
        <a className="skip-link" href="#contenido-principal">
          Saltar al contenido
        </a>
        <SiteHeader />
        <main id="contenido-principal">
          {isCatalogPage ? <CatalogPage /> : isCartPage ? <CartPage /> : <HomePage />}
        </main>
        <SiteFooter />
      </div>
    </CartProvider>
  );
}
