const destinations = [
  {
    id: 'catalogo',
    number: '01',
    title: 'Catálogo',
    description: 'Un lugar para descubrir lo que acompañará tus ideas.',
    icon: '✳',
  },
  {
    id: 'carrito',
    number: '02',
    title: 'Carrito',
    description: 'Prepara tu selección con calma, a tu propio ritmo.',
    icon: '＋',
  },
  {
    id: 'administracion',
    number: '03',
    title: 'Administración',
    description: 'Un espacio de gestión para el equipo de la papelería.',
    icon: '▤',
  },
];

// La página de inicio define el tono visual y deja puntos de entrada para las siguientes etapas.
export default function HomePage() {
  return (
    <>
      <section className="hero-section" id="inicio" aria-labelledby="welcome-title">
        <div className="container hero-section__grid">
          <div className="hero-copy">
            <p className="eyebrow"><span className="eyebrow__dot" /> Un espacio para crear</p>
            <h1 id="welcome-title">Todo empieza con una <span>buena idea.</span></h1>
            <p className="hero-copy__description">
              Encuentra un lugar para tus proyectos, tus apuntes y todo lo que todavía está por imaginarse.
            </p>
            <div className="hero-copy__actions">
              <a className="button-primary" href="/catalogo">
                Explorar la tienda <span aria-hidden="true">↗</span>
              </a>
              <span className="hero-copy__note">Retiro en local, sin complicaciones</span>
            </div>
          </div>

          <div className="hero-art" aria-hidden="true">
            <div className="hero-art__sun" />
            <div className="paper-stack paper-stack--back" />
            <div className="paper-stack paper-stack--front">
              <span className="paper-stack__label">ESPACIO PARA</span>
              <span className="paper-stack__title">nuevas<br />ideas</span>
              <span className="paper-stack__rule" />
              <span className="paper-stack__scribble">✳</span>
            </div>
            <div className="pencil-shape"><span /></div>
            <div className="hero-art__spark hero-art__spark--one">✳</div>
            <div className="hero-art__spark hero-art__spark--two">✦</div>
            <div className="hero-art__caption"><span /> Un comienzo en blanco</div>
          </div>
        </div>
        <div className="hero-section__bottom-line" />
      </section>

      <section className="destinations-section" aria-labelledby="destinations-title">
        <div className="container">
          <div className="section-heading">
            <div>
              <p className="eyebrow">El siguiente paso</p>
              <h2 id="destinations-title">Un espacio para cada idea.</h2>
            </div>
            <p className="section-heading__aside">
              Estamos preparando la tienda para que pronto puedas organizar tu compra y retirarla en el local.
            </p>
          </div>

          <div className="destination-grid">
            {destinations.map((destination) => (
              <article className="destination-card" id={destination.id} key={destination.id}>
                <div className="destination-card__top">
                  <span className="destination-card__icon" aria-hidden="true">{destination.icon}</span>
                  <span className="destination-card__number">{destination.number}</span>
                </div>
                <h3>{destination.title}</h3>
                <p>{destination.description}</p>
                <span className="destination-card__status">Disponible próximamente</span>
              </article>
            ))}
          </div>
        </div>
      </section>

      <section className="closing-note" aria-label="Retiro de pedidos">
        <div className="container closing-note__inner">
          <span className="closing-note__icon" aria-hidden="true">✳</span>
          <p>Un buen proyecto merece empezar con lo esencial.</p>
          <span className="closing-note__pickup">Compra en línea <span aria-hidden="true">·</span> Retiro en local</span>
        </div>
      </section>
    </>
  );
}
