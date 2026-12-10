// El pie cierra la estructura común y comunica el alcance de esta primera versión.
export default function SiteFooter() {
  return (
    <footer className="site-footer">
      <div className="container site-footer__inner">
        <div>
          <a className="site-footer__brand" href="/">surtiSur</a>
          <p className="site-footer__copy">Un espacio para organizar tus ideas y proyectos.</p>
        </div>
        <p className="site-footer__note">Compra en línea · Retiro en local</p>
      </div>
    </footer>
  );
}
