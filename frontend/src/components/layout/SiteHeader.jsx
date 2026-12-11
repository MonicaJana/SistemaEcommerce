import { useRef, useState } from 'react';
import { useCart } from '../../state/CartContext.jsx';

const links = [
  { href: '/', label: 'Inicio', page: 'home' },
  { href: '/catalogo', label: 'Catálogo', page: 'catalog' },
  { href: '/carrito', label: 'Carrito', page: 'cart' },
  { href: '/#administracion', label: 'Administración' },
];

// El encabezado reúne la identidad del sitio y los accesos principales.
export default function SiteHeader() {
  const [menuOpen, setMenuOpen] = useState(false);
  const menuToggleRef = useRef(null);
  const isCatalogPage = window.location.pathname.replace(/\/+$/, '') === '/catalogo';
  const isCartPage = window.location.pathname.replace(/\/+$/, '') === '/carrito';
  const { unitCount } = useCart();

  function isCurrentPage(link) {
    return (link.page === 'catalog' && isCatalogPage) ||
      (link.page === 'cart' && isCartPage) ||
      (link.page === 'home' && !isCatalogPage && !isCartPage);
  }

  function closeMenu() {
    setMenuOpen(false);
  }

  return (
    <header className="site-header">
      <div className="container site-header__inner">
        <a className="brand" href="/" aria-label="surtiSur, inicio">
          <span className="brand__mark" aria-hidden="true">
            <svg viewBox="0 0 40 40" fill="none">
              <rect x="6" y="5" width="24" height="29" rx="7" fill="currentColor" />
              <path d="M13 14h10M13 20h10M13 26h6" stroke="#F9F6EE" strokeWidth="2" strokeLinecap="round" />
              <circle cx="31" cy="29" r="6" fill="#D97E5B" />
            </svg>
          </span>
          <span className="brand__text">
            <span className="brand__name">surtiSur</span>
            <span className="brand__caption">Ideas sobre papel</span>
          </span>
        </a>

        <nav className="desktop-nav" aria-label="Navegación principal">
          {links.map((link) => (
            <a className="nav-link" href={link.href} key={link.href} aria-current={isCurrentPage(link) ? 'page' : undefined}>
              {link.label}
              {link.page === 'cart' && <span className="cart-nav-count" aria-label={`${unitCount} ${unitCount === 1 ? 'unidad' : 'unidades'} en el carrito`}>{unitCount}</span>}
            </a>
          ))}
        </nav>

        <button
          className="menu-toggle"
          id="mobile-menu-toggle"
          ref={menuToggleRef}
          type="button"
          aria-label={menuOpen ? 'Cerrar menú' : 'Abrir menú'}
          aria-expanded={menuOpen}
          aria-controls="mobile-navigation"
          onClick={() => setMenuOpen((open) => !open)}
        >
          <span aria-hidden="true" className={menuOpen ? 'menu-toggle__icon is-open' : 'menu-toggle__icon'}>
            <span />
            <span />
          </span>
        </button>
      </div>

      <nav
        className="mobile-nav"
        id="mobile-navigation"
        aria-label="Navegación móvil"
        hidden={!menuOpen}
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            closeMenu();
            menuToggleRef.current?.focus();
          }
        }}
      >
        <div className="container mobile-nav__inner">
          {links.map((link) => (
            <a className="mobile-nav__link" href={link.href} key={link.href} onClick={closeMenu} aria-current={isCurrentPage(link) ? 'page' : undefined}>
              <span>{link.label}{link.page === 'cart' && ` (${unitCount})`}</span>
              <span aria-hidden="true">↗</span>
            </a>
          ))}
        </div>
      </nav>
    </header>
  );
}
