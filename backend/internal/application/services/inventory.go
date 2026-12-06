package services

import (
	"context"
	"errors"
	"fmt"

	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/product"
)

type InventoryService struct {
	products  ports.ProductRepository
	inventory ports.InventoryRepository
}

func NewInventoryService(products ports.ProductRepository, inventoryRepo ports.InventoryRepository) *InventoryService {
	return &InventoryService{products: products, inventory: inventoryRepo}
}

func (s *InventoryService) GetInventory(ctx context.Context, productID string) (InventoryDTO, error) {
	if _, err := s.products.FindByID(ctx, product.ID(productID)); err != nil {
		return InventoryDTO{}, fmt.Errorf("verify inventory product: %w", mapNotFound(err, ErrProductNotFound))
	}
	value, err := s.inventory.FindByProductID(ctx, product.ID(productID))
	if err != nil {
		return InventoryDTO{}, fmt.Errorf("get inventory: %w", mapNotFound(err, ErrInventoryNotFound))
	}
	return inventoryDTO(value), nil
}

// AdjustInventory applies a signed stock delta; zero is a valid no-op per the domain.
func (s *InventoryService) AdjustInventory(ctx context.Context, productID string, delta int64) (InventoryDTO, error) {
	id := product.ID(productID)
	if _, err := s.products.FindByID(ctx, id); err != nil {
		return InventoryDTO{}, fmt.Errorf("verify adjustment product: %w", mapNotFound(err, ErrProductNotFound))
	}
	if _, err := s.inventory.FindByProductID(ctx, id); err != nil {
		return InventoryDTO{}, fmt.Errorf("verify adjustment inventory: %w", mapNotFound(err, ErrInventoryNotFound))
	}
	if err := s.inventory.AdjustDelta(ctx, id, delta); err != nil {
		if errors.Is(err, inventory.ErrInsufficientStock) || errors.Is(err, inventory.ErrInvalidQuantity) || errors.Is(err, inventory.ErrStockOverflow) {
			return InventoryDTO{}, fmt.Errorf("adjust inventory: %w", err)
		}
		return InventoryDTO{}, fmt.Errorf("adjust inventory: %w", mapNotFound(err, ErrInventoryNotFound))
	}
	return s.GetInventory(ctx, productID)
}
