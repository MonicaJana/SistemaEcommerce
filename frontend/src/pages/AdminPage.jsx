import { useCallback, useEffect, useState } from 'react';
import { ApiError } from '../api/client.js';
import { adjustInventory, clearAdminCSRFToken, createProduct, currentSession, getInventory, listAdminProducts, login, logout, setProductActive, updateProduct } from '../api/admin.js';

const safeError = (error, fallback = 'No pudimos completar la operación. Revisa los datos e inténtalo de nuevo.') => {
  if (error instanceof TypeError) return 'No pudimos conectar con la tienda. Revisa tu conexión.';
  if (error instanceof ApiError) {
    if (error.code === 'validation_error') return 'Revisa los datos ingresados.';
    if (error.code === 'csrf_invalid') return 'La sesión de seguridad cambió. Vuelve a iniciar sesión.';
    if (error.code === 'not_found') return 'El producto ya no está disponible. Actualiza la lista.';
  }
  return fallback;
};

export default function AdminPage() {
  const isLoginRoute = window.location.pathname.replace(/\/+$/, '') === '/admin/login';
  const [admin, setAdmin] = useState(null);
  const [checking, setChecking] = useState(!isLoginRoute);
  const [loginRequired, setLoginRequired] = useState(isLoginRoute);
  const [notice, setNotice] = useState('');

  useEffect(() => {
    let active = true;
    const expired = () => {
      clearAdminCSRFToken();
      if (!active) return;
      setAdmin(null);
      setLoginRequired(true);
      setNotice('Tu sesión expiró. Inicia sesión nuevamente.');
      window.history.replaceState({}, '', '/admin/login');
    };
    window.addEventListener('admin:unauthorized', expired);
    if (!isLoginRoute) {
      currentSession().then((session) => {
        if (active) { setAdmin({ id: session.adminId }); setChecking(false); }
      }).catch(() => {
        if (active) { setChecking(false); setLoginRequired(true); window.history.replaceState({}, '', '/admin/login'); }
      });
    }
    return () => { active = false; window.removeEventListener('admin:unauthorized', expired); };
  }, [isLoginRoute]);

  const onLogin = async (username, password) => {
    const result = await login(username, password);
    setAdmin(result);
    setLoginRequired(false);
    setNotice('');
    window.history.replaceState({}, '', '/admin/productos');
  };

  const onLogout = async () => {
    try { await logout(); }
    catch (error) {
      if (!(error instanceof ApiError && error.status === 401)) {
        setNotice(safeError(error, 'No pudimos cerrar la sesión. Inténtalo otra vez.'));
        return;
      }
    }
    setAdmin(null);
    setLoginRequired(true);
    setNotice('Sesión cerrada.');
    window.history.replaceState({}, '', '/admin/login');
  };

  if (checking) return <main className="container py-5"><p role="status">Verificando sesión administrativa…</p></main>;
  if (!admin || loginRequired) return <AdminLogin onLogin={onLogin} notice={notice} />;
  return <AdminWorkspace admin={admin} notice={notice} setNotice={setNotice} onLogout={onLogout} />;
}

function AdminLogin({ onLogin, notice }) {
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  async function submit(event) {
    event.preventDefault(); setError(''); setBusy(true);
    try { await onLogin(username.trim(), password); }
    catch (reason) {
      setError(reason instanceof ApiError && reason.status === 401
        ? 'Usuario o contraseña incorrectos.' : safeError(reason, 'No pudimos iniciar sesión. Inténtalo de nuevo.'));
    } finally { setBusy(false); setPassword(''); }
  }
  return <main className="container admin-login py-5" id="contenido-principal">
    <section className="card shadow-sm mx-auto" style={{ maxWidth: 460 }}>
      <div className="card-body p-4 p-md-5">
        <p className="text-uppercase small text-success fw-semibold">surtiSur · Administración</p>
        <h1 className="h3 mb-4">Iniciar sesión</h1>
        {notice && <div className="alert alert-info" role="status">{notice}</div>}
        {error && <div className="alert alert-danger" role="alert">{error}</div>}
        <form onSubmit={submit}>
          <div className="mb-3"><label className="form-label" htmlFor="admin-username">Usuario</label><input className="form-control" id="admin-username" autoComplete="username" required value={username} onChange={(event) => setUsername(event.target.value)} /></div>
          <div className="mb-4"><label className="form-label" htmlFor="admin-password">Contraseña</label><input className="form-control" id="admin-password" type="password" autoComplete="current-password" required value={password} onChange={(event) => setPassword(event.target.value)} /></div>
          <button className="btn btn-success w-100" type="submit" disabled={busy}>{busy ? 'Ingresando…' : 'Iniciar sesión'}</button>
        </form>
      </div>
    </section>
  </main>;
}

function AdminWorkspace({ admin, notice, setNotice, onLogout }) {
  const [section, setSection] = useState('products');
  const [products, setProducts] = useState([]);
  const [status, setStatus] = useState('loading');
  const [attempt, setAttempt] = useState(0);
  const [stocks, setStocks] = useState({});
  const loadProducts = useCallback(async () => {
    setStatus('loading');
    try { setProducts(await listAdminProducts()); setStatus('success'); }
    catch (error) { if (error instanceof ApiError && error.status === 401) return; setStatus('error'); }
  }, []);
  useEffect(() => { loadProducts(); }, [loadProducts, attempt]);

  useEffect(() => {
    if (section !== 'inventory' || products.length === 0) return;
    let active = true;
    Promise.all(products.map(async (product) => {
      try { return [product.id, await getInventory(product.id)]; }
      catch (error) { return [product.id, { error: safeError(error) }]; }
    })).then((entries) => { if (active) setStocks(Object.fromEntries(entries)); });
    return () => { active = false; };
  }, [section, products]);

  const saveProduct = async (product, values) => {
    try {
      const saved = product ? await updateProduct(product.id, values) : await createProduct(values);
      setProducts((current) => product ? current.map((item) => item.id === saved.id ? saved : item) : [saved, ...current]);
      setNotice(product ? 'Producto actualizado.' : 'Producto creado con inventario inicial.');
      return true;
    } catch (error) { setNotice(safeError(error)); return false; }
  };

  const changeActive = async (product) => {
    const action = product.active ? 'desactivar' : 'activar';
    if (!window.confirm(`¿Deseas ${action} «${product.name}»?`)) return;
    try {
      const saved = await setProductActive(product.id, !product.active);
      setProducts((current) => current.map((item) => item.id === saved.id ? saved : item));
      setNotice(`Producto ${saved.active ? 'activado' : 'desactivado'}.`);
    } catch (error) { setNotice(safeError(error)); }
  };

  const changeStock = async (productId, delta) => {
    try {
      const result = await adjustInventory(productId, delta);
      setStocks((current) => ({ ...current, [productId]: result }));
      setNotice('Existencias actualizadas.');
      return true;
    } catch (error) { setNotice(safeError(error, 'No se pudo ajustar el inventario. Comprueba que haya existencias suficientes.')); return false; }
  };

  return <main className="admin-shell" id="contenido-principal">
    <header className="admin-header"><div className="container d-flex flex-wrap justify-content-between align-items-center gap-3 py-3">
      <div><a className="text-decoration-none text-success fw-bold" href="/">surtiSur</a><h1 className="h4 mb-0 mt-1">Administración</h1></div>
      <div className="d-flex align-items-center gap-3"><span className="text-secondary">{admin.username || 'Administrador'}</span><button className="btn btn-outline-secondary btn-sm" onClick={onLogout}>Cerrar sesión</button></div>
    </div></header>
    <div className="container py-4">
      <nav className="nav nav-pills mb-4" aria-label="Secciones administrativas">
        <button className={`nav-link ${section === 'products' ? 'active' : ''}`} aria-current={section === 'products' ? 'page' : undefined} onClick={() => setSection('products')}>Productos</button>
        <button className={`nav-link ${section === 'inventory' ? 'active' : ''}`} aria-current={section === 'inventory' ? 'page' : undefined} onClick={() => setSection('inventory')}>Inventario</button>
      </nav>
      {notice && <div className="alert alert-info" role="status">{notice}</div>}
      {section === 'products' ? <>
        <div className="d-flex flex-wrap justify-content-between align-items-center gap-2 mb-3"><div><h2 className="h3">Productos</h2><p className="text-secondary mb-0">Gestiona el catálogo y su disponibilidad.</p></div><button className="btn btn-success" onClick={() => setSection('create')}>Crear producto</button></div>
        {section === 'create' && <ProductForm onCancel={() => setSection('products')} onSave={async (values) => { if (await saveProduct(null, values)) setSection('products'); }} />}
        {status === 'loading' && <p role="status">Cargando productos…</p>}
        {status === 'error' && <div className="alert alert-danger" role="alert">No pudimos cargar los productos. <button className="btn btn-link p-0" onClick={() => setAttempt((x) => x + 1)}>Volver a intentar</button></div>}
        {status === 'success' && products.length === 0 && <p role="status">Todavía no hay productos registrados.</p>}
        {status === 'success' && products.length > 0 && <div className="table-responsive"><table className="table align-middle"><thead><tr><th>Producto</th><th>Precio</th><th>Estado</th><th>Acciones</th></tr></thead><tbody>{products.map((product) => <ProductRow key={product.id} product={product} onSave={saveProduct} onToggle={changeActive} />)}</tbody></table></div>}
      </> : section === 'inventory' ? <>
        <h2 className="h3">Inventario</h2><p className="text-secondary">Los ajustes se envían como delta; un valor negativo retira existencias y el backend impide que el stock quede bajo cero.</p>
        {status === 'loading' && <p role="status">Cargando productos…</p>}
        {status === 'error' && <div className="alert alert-danger" role="alert">No pudimos cargar los productos. <button className="btn btn-link p-0" onClick={() => setAttempt((x) => x + 1)}>Volver a intentar</button></div>}
        {status === 'success' && products.length === 0 && <p role="status">No hay productos para consultar.</p>}
        {products.map((product) => <InventoryRow key={product.id} product={product} value={stocks[product.id]} onAdjust={changeStock} />)}
      </> : null}
      {section === 'create' && <ProductForm onCancel={() => setSection('products')} onSave={async (values) => { if (await saveProduct(null, values)) setSection('products'); }} />}
    </div>
  </main>;
}

function ProductRow({ product, onSave, onToggle }) {
  const [editing, setEditing] = useState(false);
  return <>
    <tr><td><strong>{product.name}</strong><div className="small text-secondary">{product.description}</div></td><td>{formatMoney(product.priceCents)}</td><td><span className={`badge ${product.active ? 'text-bg-success' : 'text-bg-secondary'}`}>{product.active ? 'Activo' : 'Inactivo'}</span></td><td className="text-nowrap"><button className="btn btn-sm btn-outline-success me-2" onClick={() => setEditing((value) => !value)}>{editing ? 'Cerrar edición' : 'Editar'}</button><button className="btn btn-sm btn-outline-secondary" onClick={() => onToggle(product)}>{product.active ? 'Desactivar' : 'Activar'}</button></td></tr>
    {editing && <tr><td colSpan="4"><ProductForm product={product} onCancel={() => setEditing(false)} onSave={async (values) => { if (await onSave(product, values)) setEditing(false); }} /></td></tr>}
  </>;
}

function ProductForm({ product, onSave, onCancel }) {
  const [name, setName] = useState(product?.name ?? '');
  const [description, setDescription] = useState(product?.description ?? '');
  const [price, setPrice] = useState(product ? String(product.priceCents) : '');
  const [stock, setStock] = useState('0');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  async function submit(event) {
    event.preventDefault();
    const cents = Number(price); const initialStock = Number(stock);
    if (!name.trim() || !Number.isSafeInteger(cents) || cents < 0 || (!product && (!Number.isSafeInteger(initialStock) || initialStock < 0))) { setError('Ingresa nombre, precio en centavos y existencias iniciales válidos.'); return; }
    setError(''); setBusy(true);
    const values = { name: name.trim(), description: description.trim(), priceCents: cents };
    if (!product) values.initialStock = initialStock;
    try { await onSave(values); } finally { setBusy(false); }
  }
  return <form className="card card-body mb-3" noValidate onSubmit={submit}>
    <h3 className="h5">{product ? 'Editar producto' : 'Nuevo producto'}</h3>
    {error && <p role="alert" className="text-danger">{error}</p>}
    <div className="row g-3"><div className="col-md-6"><label className="form-label" htmlFor={`product-name-${product?.id ?? 'new'}`}>Nombre</label><input id={`product-name-${product?.id ?? 'new'}`} className="form-control" required value={name} onChange={(event) => setName(event.target.value)} /></div>
      <div className="col-md-6"><label className="form-label" htmlFor={`product-description-${product?.id ?? 'new'}`}>Descripción</label><input id={`product-description-${product?.id ?? 'new'}`} className="form-control" value={description} onChange={(event) => setDescription(event.target.value)} /></div>
      <div className="col-md-6"><label className="form-label" htmlFor={`product-price-${product?.id ?? 'new'}`}>Precio (centavos)</label><input id={`product-price-${product?.id ?? 'new'}`} type="number" min="0" step="1" className="form-control" required value={price} onChange={(event) => setPrice(event.target.value)} /></div>
      {!product && <div className="col-md-6"><label className="form-label" htmlFor="product-stock-new">Existencias iniciales</label><input id="product-stock-new" type="number" min="0" step="1" className="form-control" required value={stock} onChange={(event) => setStock(event.target.value)} /></div>}</div>
    <div className="d-flex gap-2 mt-3"><button className="btn btn-success" disabled={busy}>{busy ? 'Guardando…' : 'Guardar'}</button><button className="btn btn-outline-secondary" type="button" onClick={onCancel}>Cancelar</button></div>
  </form>;
}

function InventoryRow({ product, value, onAdjust }) {
  const [delta, setDelta] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  async function submit(event) {
    event.preventDefault(); const amount = Number(delta);
    if (!Number.isSafeInteger(amount) || amount === 0) { setError('Ingresa un ajuste entero distinto de cero.'); return; }
    if (Number.isSafeInteger(value?.stock) && (!Number.isSafeInteger(value.stock + amount) || value.stock + amount < 0)) { setError('El ajuste no puede dejar existencias negativas.'); return; }
    setError(''); setBusy(true);
    try { if (await onAdjust(product.id, amount)) setDelta(''); }
    finally { setBusy(false); }
  }
  return <section className="card card-body mb-3" aria-label={`Inventario de ${product.name}`}>
    <div className="d-flex flex-wrap justify-content-between align-items-center gap-2"><div><h3 className="h5 mb-1">{product.name}</h3><span className="text-secondary">{product.active ? 'Activo' : 'Inactivo'}</span></div><p className="mb-0"><strong>Existencias: </strong>{value?.stock ?? (value?.error ? 'No disponibles' : 'Consultando…')}</p></div>
    {value?.error && <p className="text-danger mt-2 mb-0" role="alert">No se pudieron consultar las existencias.</p>}
    <form className="row g-2 align-items-end mt-2" onSubmit={submit}><div className="col-sm-5"><label className="form-label" htmlFor={`inventory-delta-${product.id}`}>Ajuste (unidades)</label><input id={`inventory-delta-${product.id}`} type="number" step="1" className="form-control" value={delta} onChange={(event) => setDelta(event.target.value)} placeholder="Ej.: 5 o -2" /></div><div className="col-sm-auto"><button className="btn btn-outline-success" disabled={busy}>{busy ? 'Actualizando…' : 'Aplicar ajuste'}</button></div></form>
    {error && <p className="text-danger mt-2 mb-0" role="alert">{error}</p>}
  </section>;
}

function formatMoney(cents) { return new Intl.NumberFormat('es-EC', { style: 'currency', currency: 'USD' }).format(cents / 100); }
