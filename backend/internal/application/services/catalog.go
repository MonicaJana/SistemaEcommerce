package services

import (
	"context"
	"errors"
	"fmt"

	"sistemaecommerce/backend/internal/application/identity"
	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/product"
)

type CatalogService struct {
	products   ports.ProductRepository
	inventory  ports.InventoryRepository
	transactor ports.Transactor
}

func NewCatalogService(products ports.ProductRepository, inventoryRepo ports.InventoryRepository, transactor ports.Transactor) *CatalogService {
	return &CatalogService{products: products, inventory: inventoryRepo, transactor: transactor}
}

func (s *CatalogService) ListProducts(ctx context.Context, filter ProductFilter) ([]ProductDTO, error) {
	values, err := s.products.List(ctx, ports.ProductQuery{
		Search: filter.Search, Offset: filter.Offset, Limit: filter.Limit, ActiveOnly: filter.ActiveOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	result := make([]ProductDTO, 0, len(values))
	for _, value := range values {
		result = append(result, productDTO(value))
	}
	return result, nil
}

func (s *CatalogService) GetProduct(ctx context.Context, id string) (ProductDTO, error) {
	value, err := s.products.FindByID(ctx, product.ID(id))
	if err != nil {
		return ProductDTO{}, fmt.Errorf("get product: %w", mapNotFound(err, ErrProductNotFound))
	}
	return productDTO(value), nil
}

func (s *CatalogService) CreateProduct(ctx context.Context, input CreateProductInput) (ProductDTO, error) {
	id, err := identity.NewUUID()
	if err != nil {
		return ProductDTO{}, fmt.Errorf("generate product ID: %w", err)
	}
	value, err := product.NewProduct(product.ID(id), input.Name, input.Description, input.PriceCents)
	if err != nil {
		return ProductDTO{}, fmt.Errorf("create product: %w", err)
	}
	initialInventory, err := inventory.NewInventoryItem(value.ID(), input.InitialStock)
	if err != nil {
		return ProductDTO{}, fmt.Errorf("create initial inventory: %w", err)
	}

	err = s.transactor.WithinTransaction(ctx, func(repositories ports.TransactionRepositories) error {
		if err := repositories.Products.Create(ctx, value); err != nil {
			return fmt.Errorf("persist product: %w", err)
		}
		if err := repositories.Inventory.Create(ctx, initialInventory); err != nil {
			return fmt.Errorf("persist initial inventory: %w", err)
		}
		return nil
	})
	if err != nil {
		return ProductDTO{}, fmt.Errorf("create product transaction: %w", err)
	}
	return productDTO(value), nil
}

func (s *CatalogService) UpdateProduct(ctx context.Context, input UpdateProductInput) (ProductDTO, error) {
	err := s.transactor.WithinTransaction(ctx, func(repositories ports.TransactionRepositories) error {
		value, err := repositories.Products.FindByID(ctx, product.ID(input.ID))
		if err != nil {
			return fmt.Errorf("load product for update: %w", mapNotFound(err, ErrProductNotFound))
		}
		if err := value.ChangeDetails(input.Name, input.Description); err != nil {
			return fmt.Errorf("update product details: %w", err)
		}
		if err := value.ChangePrice(input.PriceCents); err != nil {
			return fmt.Errorf("update product price: %w", err)
		}
		if err := repositories.Products.Update(ctx, value); err != nil {
			return fmt.Errorf("persist product update: %w", mapNotFound(err, ErrProductNotFound))
		}
		return nil
	})
	if err != nil {
		return ProductDTO{}, fmt.Errorf("update product transaction: %w", err)
	}
	return s.GetProduct(ctx, input.ID)
}

func (s *CatalogService) ActivateProduct(ctx context.Context, id string) (ProductDTO, error) {
	return s.setProductActive(ctx, id, true)
}

func (s *CatalogService) DeactivateProduct(ctx context.Context, id string) (ProductDTO, error) {
	return s.setProductActive(ctx, id, false)
}

func (s *CatalogService) setProductActive(ctx context.Context, id string, active bool) (ProductDTO, error) {
	err := s.transactor.WithinTransaction(ctx, func(repositories ports.TransactionRepositories) error {
		value, err := repositories.Products.FindByID(ctx, product.ID(id))
		if err != nil {
			return fmt.Errorf("load product status: %w", mapNotFound(err, ErrProductNotFound))
		}
		if active {
			err = value.Activate()
		} else {
			err = value.Deactivate()
		}
		if err != nil {
			return fmt.Errorf("change product status: %w", err)
		}
		if err := repositories.Products.Update(ctx, value); err != nil {
			return fmt.Errorf("persist product status: %w", mapNotFound(err, ErrProductNotFound))
		}
		return nil
	})
	if err != nil {
		return ProductDTO{}, fmt.Errorf("update product status transaction: %w", err)
	}
	return s.GetProduct(ctx, id)
}

func mapNotFound(err, applicationError error) error {
	if errors.Is(err, ports.ErrNotFound) {
		return fmt.Errorf("%w: %w", applicationError, err)
	}
	return err
}
