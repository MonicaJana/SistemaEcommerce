package services

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"sistemaecommerce/backend/internal/application/identity"
	"sistemaecommerce/backend/internal/application/ports"
	"sistemaecommerce/backend/internal/domain/inventory"
	"sistemaecommerce/backend/internal/domain/order"
	"sistemaecommerce/backend/internal/domain/product"
)

type OrderService struct {
	products   ports.ProductRepository
	inventory  ports.InventoryRepository
	orders     ports.OrderRepository
	transactor ports.Transactor
}

func NewOrderService(products ports.ProductRepository, inventoryRepo ports.InventoryRepository, orders ports.OrderRepository, transactor ports.Transactor) *OrderService {
	return &OrderService{products: products, inventory: inventoryRepo, orders: orders, transactor: transactor}
}

func (s *OrderService) CreateOrder(ctx context.Context, input CreateOrderInput) (OrderDTO, error) {
	if len(input.Items) == 0 {
		return OrderDTO{}, fmt.Errorf("%w: el pedido requiere al menos una línea", ErrInvalidInput)
	}
	customer, err := order.NewCustomerInfo(input.Customer.Name, input.Customer.Phone, input.Customer.Email)
	if err != nil {
		return OrderDTO{}, fmt.Errorf("validate order customer: %w", err)
	}
	delivery, err := order.NewDeliveryInfo(order.DeliveryMethod(input.DeliveryMethod))
	if err != nil {
		return OrderDTO{}, fmt.Errorf("validate order delivery: %w", err)
	}
	grouped, err := groupOrderInput(input.Items)
	if err != nil {
		return OrderDTO{}, err
	}

	items := make([]order.OrderItem, 0, len(grouped))
	productSnapshots := make(map[product.ID]product.Product, len(grouped))
	for _, line := range grouped {
		value, err := s.products.FindByID(ctx, line.productID)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return OrderDTO{}, &OrderProductNotFoundError{ProductID: string(line.productID)}
			}
			return OrderDTO{}, fmt.Errorf("load order product %q: %w", line.productID, mapNotFound(err, ErrProductNotFound))
		}
		if err := value.EnsureAvailable(); err != nil {
			return OrderDTO{}, &OrderProductUnavailableError{ProductID: string(line.productID), ProductName: value.Name()}
		}
		productSnapshots[line.productID] = value
		item, err := order.NewOrderItem(value.ID(), value.Name(), line.quantity, value.PriceCents())
		if err != nil {
			return OrderDTO{}, fmt.Errorf("build order line %q: %w", line.productID, err)
		}
		items = append(items, item)
	}

	orderID, err := identity.NewUUID()
	if err != nil {
		return OrderDTO{}, fmt.Errorf("generate order ID: %w", err)
	}
	value, err := order.NewOrder(order.ID(orderID), customer, delivery, items, time.Now().UTC())
	if err != nil {
		return OrderDTO{}, fmt.Errorf("build order: %w", err)
	}
	stockLines := append([]order.OrderItem(nil), value.Items()...)
	sort.Slice(stockLines, func(i, j int) bool { return stockLines[i].ProductID() < stockLines[j].ProductID() })

	err = s.transactor.WithinTransaction(ctx, func(repositories ports.TransactionRepositories) error {
		for _, line := range grouped {
			current, err := repositories.Products.FindByID(ctx, line.productID)
			if err != nil {
				if errors.Is(err, ports.ErrNotFound) {
					return &OrderProductNotFoundError{ProductID: string(line.productID)}
				}
				return fmt.Errorf("revalidate order product %q: %w", line.productID, mapNotFound(err, ErrProductNotFound))
			}
			if err := current.EnsureAvailable(); err != nil {
				return &OrderProductUnavailableError{ProductID: string(line.productID), ProductName: current.Name()}
			}
			snapshot := productSnapshots[line.productID]
			if current.PriceCents() != snapshot.PriceCents() {
				return &OrderPriceChangedError{
					ProductID: string(line.productID), ProductName: current.Name(),
					PreviousPrice: snapshot.PriceCents(), CurrentPrice: current.PriceCents(),
				}
			}
			if current.Name() != snapshot.Name() || current.Description() != snapshot.Description() {
				return fmt.Errorf("product %q changed while creating order: %w", line.productID, ErrConflict)
			}
		}
		for _, item := range stockLines {
			if err := repositories.Inventory.DecreaseIfEnough(ctx, item.ProductID(), item.Quantity()); err != nil {
				if errors.Is(err, inventory.ErrInsufficientStock) {
					current, readErr := repositories.Inventory.FindByProductID(ctx, item.ProductID())
					if readErr != nil {
						return fmt.Errorf("read stock after failed reservation for product %q: %w", item.ProductID(), readErr)
					}
					snapshot := productSnapshots[item.ProductID()]
					return &InsufficientStockError{
						ProductID: string(item.ProductID()), ProductName: snapshot.Name(),
						Requested: item.Quantity(), Available: current.Stock(),
					}
				}
				if errors.Is(err, ports.ErrNotFound) {
					return fmt.Errorf("reserve product %q stock: %w", item.ProductID(), ErrInventoryNotFound)
				}
				return fmt.Errorf("reserve product %q stock: %w", item.ProductID(), err)
			}
		}
		if err := repositories.Orders.Create(ctx, value); err != nil {
			return fmt.Errorf("persist order: %w", err)
		}
		return nil
	})
	if err != nil {
		return OrderDTO{}, fmt.Errorf("create order transaction: %w", err)
	}
	return orderDTO(value), nil
}

func (s *OrderService) GetOrder(ctx context.Context, id string) (OrderDTO, error) {
	value, err := s.orders.FindByID(ctx, order.ID(id))
	if err != nil {
		return OrderDTO{}, fmt.Errorf("get order: %w", mapNotFound(err, ErrOrderNotFound))
	}
	return orderDTO(value), nil
}

func (s *OrderService) ListOrders(ctx context.Context) ([]OrderDTO, error) {
	values, err := s.orders.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}
	result := make([]OrderDTO, 0, len(values))
	for _, value := range values {
		result = append(result, orderDTO(value))
	}
	return result, nil
}

func (s *OrderService) CancelOrder(ctx context.Context, id string) (OrderDTO, error) {
	orderID := order.ID(id)
	cancelledAt := time.Now().UTC()
	err := s.transactor.WithinTransaction(ctx, func(repositories ports.TransactionRepositories) error {
		current, err := repositories.Orders.FindByID(ctx, orderID)
		if err != nil {
			return fmt.Errorf("load order for cancellation: %w", mapNotFound(err, ErrOrderNotFound))
		}
		if err := current.Cancel(cancelledAt); err != nil {
			return fmt.Errorf("cancel order: %w", err)
		}
		if err := repositories.Orders.Transition(ctx, order.Pending, current); err != nil {
			return fmt.Errorf("persist order cancellation: %w", err)
		}
		items := current.Items()
		sort.Slice(items, func(i, j int) bool { return items[i].ProductID() < items[j].ProductID() })
		for _, item := range items {
			if err := repositories.Inventory.Increase(ctx, item.ProductID(), item.Quantity()); err != nil {
				if errors.Is(err, ports.ErrNotFound) {
					return fmt.Errorf("restore product %q stock: %w", item.ProductID(), ErrInventoryNotFound)
				}
				return fmt.Errorf("restore product %q stock: %w", item.ProductID(), err)
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, ports.ErrConflict) {
			return OrderDTO{}, fmt.Errorf("cancel order: %w", err)
		}
		if errors.Is(err, order.ErrInvalidTransition) {
			return OrderDTO{}, fmt.Errorf("cancel order: %w", err)
		}
		return OrderDTO{}, fmt.Errorf("cancel order transaction: %w", err)
	}
	return s.GetOrder(ctx, id)
}

type groupedOrderLine struct {
	productID product.ID
	quantity  int64
}

func groupOrderInput(items []OrderLineInput) ([]groupedOrderLine, error) {
	grouped := make([]groupedOrderLine, 0, len(items))
	indexByProduct := make(map[product.ID]int, len(items))
	for _, line := range items {
		id := product.ID(strings.TrimSpace(line.ProductID))
		if id == "" {
			return nil, fmt.Errorf("%w: productId es requerido", ErrInvalidInput)
		}
		if line.Quantity <= 0 {
			return nil, order.ErrInvalidQuantity
		}
		index, exists := indexByProduct[id]
		if !exists {
			indexByProduct[id] = len(grouped)
			grouped = append(grouped, groupedOrderLine{productID: id, quantity: line.Quantity})
			continue
		}
		if grouped[index].quantity > math.MaxInt64-line.Quantity {
			return nil, order.ErrQuantityOverflow
		}
		grouped[index].quantity += line.Quantity
	}
	return grouped, nil
}
