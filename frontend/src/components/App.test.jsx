import React from 'react';
import { fireEvent, render, screen } from '@testing-library/react';
import App from './App.jsx';

describe('estructura inicial de la aplicación', () => {
  it('muestra la bienvenida, los accesos principales y el pie de página', () => {
    render(<App />);

    expect(screen.getByRole('heading', { name: /todo empieza con una buena idea/i })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Saltar al contenido' }).getAttribute('href')).toBe('#contenido-principal');
    expect(screen.getByRole('navigation', { name: 'Navegación principal' })).toBeTruthy();
    expect(screen.getByRole('link', { name: 'Catálogo' }).getAttribute('href')).toBe('/catalogo');
    expect(screen.getByRole('link', { name: 'Carrito' }).getAttribute('href')).toBe('/#carrito');
    expect(screen.getByRole('link', { name: 'Administración' }).getAttribute('href')).toBe('/#administracion');
    expect(screen.getByRole('link', { name: 'Explorar la tienda' }).getAttribute('href')).toBe('/catalogo');
    expect(screen.getByText('Compra en línea · Retiro en local')).toBeTruthy();
  });

  it('deja claro que las secciones futuras todavía están en preparación', () => {
    render(<App />);

    expect(screen.getAllByText('Disponible próximamente')).toHaveLength(3);
    expect(screen.queryByText(/\$\s?\d/)).toBeNull();
  });

  it('abre el menú móvil y lo cierra al elegir una sección', () => {
    render(<App />);
    const toggle = screen.getByRole('button', { name: 'Abrir menú' });

    fireEvent.click(toggle);

    expect(screen.getByRole('button', { name: 'Cerrar menú' }).getAttribute('aria-expanded')).toBe('true');
    const mobileCatalogLink = screen.getByRole('navigation', { name: 'Navegación móvil' }).querySelector('a');
    fireEvent.click(mobileCatalogLink);

    expect(screen.queryByRole('navigation', { name: 'Navegación móvil' })).toBeNull();
    expect(screen.getByRole('button', { name: 'Abrir menú' }).getAttribute('aria-expanded')).toBe('false');
  });

  it('permite cerrar el menú móvil con Escape y devuelve el foco al control', () => {
    render(<App />);
    fireEvent.click(screen.getByRole('button', { name: 'Abrir menú' }));
    const mobileNavigation = screen.getByRole('navigation', { name: 'Navegación móvil' });

    fireEvent.keyDown(mobileNavigation, { key: 'Escape' });

    expect(screen.queryByRole('navigation', { name: 'Navegación móvil' })).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Abrir menú' }));
  });
});
