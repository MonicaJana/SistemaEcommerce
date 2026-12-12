import SiteFooter from './layout/SiteFooter.jsx';
import SiteHeader from './layout/SiteHeader.jsx';
import HomePage from '../pages/HomePage.jsx';
import CatalogPage from '../pages/CatalogPage.jsx';
import CartPage from '../pages/CartPage.jsx';
import CheckoutPage from '../pages/CheckoutPage.jsx';
import AdminPage from '../pages/AdminPage.jsx';
import { CartProvider } from '../state/CartContext.jsx';

export default function App() {
  const path = window.location.pathname.replace(/\/+$/, '');
  if (path === '/admin' || path.startsWith('/admin/')) return <AdminPage />;
  const isCatalogPage = path === '/catalogo';
  const isCartPage = path === '/carrito';
  const isCheckoutPage = path === '/checkout';

  return (
    <CartProvider>
      <div className="app-shell">
        <a className="skip-link" href="#contenido-principal">
          Saltar al contenido
        </a>
        <SiteHeader />
        <main id="contenido-principal">
          {isCatalogPage ? <CatalogPage /> : isCartPage ? <CartPage /> : isCheckoutPage ? <CheckoutPage /> : <HomePage />}
        </main>
        <SiteFooter />
      </div>
    </CartProvider>
  );
}
