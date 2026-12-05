package repository

import (
	"context"
	"ecommerce-catalog-api/domain"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type orderRepository struct {
	db *gorm.DB
}

func NewOrderRepository(db *gorm.DB) domain.OrderRepository {
	return &orderRepository{db: db}
}

func (r *orderRepository) CreateWithItems(ctx context.Context, order *domain.Order, items []*domain.OrderItem) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		order.StockReduced = false
		if err := tx.Create(order).Error; err != nil {
			return fmt.Errorf("failed to create order header: %w", err)
		}
		for _, item := range items {
			if err := tx.Create(item).Error; err != nil {
				return fmt.Errorf("failed to create order item: %w", err)
			}
		}
		return nil
	})
}

func (r *orderRepository) ProcessPaymentNotification(ctx context.Context, externalID string, amount int, status domain.PaymentStatus, paymentMethod string) (*domain.PaymentNotificationResult, error) {
	var result *domain.PaymentNotificationResult
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order domain.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("external_id = ?", externalID).
			First(&order).Error; err != nil {
			return fmt.Errorf("failed to find order for payment notification: %w", err)
		}
		if order.TotalAmount != amount {
			return fmt.Errorf("payment amount mismatch for order %s", externalID)
		}

		if order.StockReduced {
			result = &domain.PaymentNotificationResult{Order: &order}
			return nil
		}

		settledTransition := false
		if status == domain.PaymentStatusSettled {
			quantities := make(map[uuid.UUID]int, len(order.Items))
			if err := tx.Where("order_id = ?", order.ID).Find(&order.Items).Error; err != nil {
				return fmt.Errorf("failed to load order items: %w", err)
			}
			for _, item := range order.Items {
				quantities[item.ProductVariantID] += item.Quantity
			}

			variantIDs := make([]uuid.UUID, 0, len(quantities))
			for variantID := range quantities {
				variantIDs = append(variantIDs, variantID)
			}
			sort.Slice(variantIDs, func(i, j int) bool {
				return variantIDs[i].String() < variantIDs[j].String()
			})

			for _, variantID := range variantIDs {
				quantity := quantities[variantID]
				updateResult := tx.Model(&domain.ProductVariant{}).
					Where("id = ? AND is_active = ? AND stock >= ?", variantID, true, quantity).
					UpdateColumn("stock", gorm.Expr("stock - ?", quantity))
				if updateResult.Error != nil {
					return fmt.Errorf("failed to reduce stock for product variant %s: %w", variantID, updateResult.Error)
				}
				if updateResult.RowsAffected != 1 {
					return fmt.Errorf("insufficient stock or inactive product variant: %s", variantID)
				}
			}
			settledTransition = order.PaymentStatus != domain.PaymentStatusSettled
		} else if order.PaymentStatus == domain.PaymentStatusSettled {
			result = &domain.PaymentNotificationResult{Order: &order}
			return nil
		}

		updates := map[string]interface{}{
			"payment_status": status,
			"stock_reduced":  status == domain.PaymentStatusSettled,
		}
		if paymentMethod != "" {
			updates["payment_method"] = paymentMethod
		}

		if status == domain.PaymentStatusSettled &&
			(order.FulfillmentStatus == "" || order.FulfillmentStatus == domain.FulfillmentStatusNotApplicable) {
			if order.ShippingMethod == domain.ShippingMethodPickupStore {
				updates["fulfillment_status"] = domain.FulfillmentStatusReadyToPickup
				order.FulfillmentStatus = domain.FulfillmentStatusReadyToPickup
			} else {
				updates["fulfillment_status"] = domain.FulfillmentStatusProcessing
				order.FulfillmentStatus = domain.FulfillmentStatusProcessing
			}
		}

		if err := tx.Model(&order).Updates(updates).Error; err != nil {
			return fmt.Errorf("failed to update order payment status: %w", err)
		}

		order.PaymentStatus = status
		if paymentMethod != "" {
			order.PaymentMethod = &paymentMethod
		}
		order.StockReduced = status == domain.PaymentStatusSettled
		result = &domain.PaymentNotificationResult{
			Order:             &order,
			SettledTransition: settledTransition,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (r *orderRepository) FindByID(ctx context.Context, id uuid.UUID) (*domain.Order, error) {
	var order domain.Order
	if err := r.db.WithContext(ctx).
		Preload("Items.ProductVariant.Product").
		First(&order, "id = ?", id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) FindByExternalIDAndEmail(ctx context.Context, externalID, email string) (*domain.Order, error) {
	var order domain.Order
	if err := r.db.WithContext(ctx).
		Preload("Items.ProductVariant.Product").
		Where("external_id = ? AND LOWER(customer_email) = ?", strings.TrimSpace(externalID), strings.ToLower(strings.TrimSpace(email))).
		First(&order).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, err
	}
	return &order, nil
}

func (r *orderRepository) FindAll(ctx context.Context) ([]domain.Order, error) {
	var orders []domain.Order
	err := r.db.WithContext(ctx).
		Preload("Items.ProductVariant.Product").
		Order("created_at DESC").
		Find(&orders).Error
	return orders, err
}

func (r *orderRepository) FindByUserID(ctx context.Context, userID uuid.UUID) ([]domain.Order, error) {
	var orders []domain.Order
	if err := r.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Preload("Items.ProductVariant.Product").
		Order("created_at DESC").
		Find(&orders).Error; err != nil {
		return nil, err
	}
	return orders, nil
}

func (r *orderRepository) Update(ctx context.Context, order *domain.Order) error {
	return r.db.WithContext(ctx).Save(order).Error
}

func (r *orderRepository) UpdateShipment(ctx context.Context, id uuid.UUID, target domain.FulfillmentStatus, trackingNumber string) (*domain.ShipmentUpdateResult, error) {
	var result *domain.ShipmentUpdateResult
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var order domain.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Preload("Items.ProductVariant.Product").
			First(&order, "id = ?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrOrderNotFound
			}
			return err
		}

		trackingSet, completed, err := domain.ValidateFulfillmentTransition(order, target, trackingNumber)
		if err != nil {
			return err
		}

		updates := map[string]interface{}{"fulfillment_status": target}
		if trackingSet {
			trimmed := strings.TrimSpace(trackingNumber)
			updates["tracking_number"] = trimmed
			order.TrackingNumber = &trimmed
		}
		if err := tx.Model(&domain.Order{}).Where("id = ?", order.ID).Updates(updates).Error; err != nil {
			return err
		}

		order.FulfillmentStatus = target
		result = &domain.ShipmentUpdateResult{
			Order:             &order,
			TrackingNumberSet: trackingSet,
			Completed:         completed,
			NewStatus:         target,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
