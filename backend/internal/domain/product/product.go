package product

import (
	"errors"
	"fmt"
	"strings"
)

type ID string

var (
	ErrInvalidProduct     = errors.New("producto inválido")
	ErrInvalidPrice       = errors.New("precio inválido")
	ErrProductUnavailable = errors.New("producto no disponible")
)

// Product mantiene privados sus datos para que los cambios pasen por validaciones.
type Product struct {
	id          ID
	name        string
	description string
	priceCents  int64
	active      bool
}

func NewProduct(id ID, name, description string, priceCents int64) (Product, error) {
	id = ID(strings.TrimSpace(string(id)))
	name = strings.TrimSpace(name)
	if id == "" || name == "" {
		return Product{}, fmt.Errorf("%w: se requieren identificador y nombre", ErrInvalidProduct)
	}
	if priceCents < 0 {
		return Product{}, ErrInvalidPrice
	}

	return Product{
		id:          id,
		name:        name,
		description: strings.TrimSpace(description),
		priceCents:  priceCents,
		active:      true,
	}, nil
}

func (p Product) ID() ID              { return p.id }
func (p Product) Name() string        { return p.name }
func (p Product) Description() string { return p.description }
func (p Product) PriceCents() int64   { return p.priceCents }
func (p Product) Active() bool        { return p.active }

func (p *Product) ChangeDetails(name, description string) error {
	if p.id == "" || p.name == "" {
		return ErrInvalidProduct
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("%w: el nombre no puede estar vacío", ErrInvalidProduct)
	}
	p.name = name
	p.description = strings.TrimSpace(description)
	return nil
}

func (p *Product) ChangePrice(priceCents int64) error {
	if p.id == "" || p.name == "" {
		return ErrInvalidProduct
	}
	if priceCents < 0 {
		return ErrInvalidPrice
	}
	p.priceCents = priceCents
	return nil
}

func (p *Product) Activate() error {
	if p.id == "" || p.name == "" || p.priceCents < 0 {
		return ErrInvalidProduct
	}
	p.active = true
	return nil
}

func (p *Product) Deactivate() error {
	if p.id == "" || p.name == "" || p.priceCents < 0 {
		return ErrInvalidProduct
	}
	p.active = false
	return nil
}

func (p Product) EnsureAvailable() error {
	if p.id == "" || p.name == "" || p.priceCents < 0 {
		return ErrInvalidProduct
	}
	if !p.active {
		return ErrProductUnavailable
	}
	return nil
}
