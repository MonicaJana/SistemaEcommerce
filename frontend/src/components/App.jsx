import SiteFooter from './layout/SiteFooter.jsx';
import SiteHeader from './layout/SiteHeader.jsx';
import HomePage from '../pages/HomePage.jsx';
import CatalogPage from '../pages/CatalogPage.jsx';

export default function App() {
  const isCatalogPage = window.location.pathname.replace(/\/+$/, '') === '/catalogo';

  return (
    <div className="app-shell">
      <a className="skip-link" href="#contenido-principal">
        Saltar al contenido
      </a>
      <SiteHeader />
      <main id="contenido-principal">
        {isCatalogPage ? <CatalogPage /> : <HomePage />}
      </main>
      <SiteFooter />
    </div>
  );
}
