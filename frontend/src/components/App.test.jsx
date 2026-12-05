import React from 'react';
import { render, screen } from '@testing-library/react';
import App from './App.jsx';

describe('App', () => {
  it('muestra el nombre del proyecto', () => {
    render(<App />);

    expect(screen.getByRole('heading', { name: 'SistemaEcommerce' })).toBeTruthy();
    expect(screen.getByText('Entorno de desarrollo preparado.')).toBeTruthy();
  });
});
