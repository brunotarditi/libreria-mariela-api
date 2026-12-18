package requests

import (
	"fmt"
	"libreria/models"

	"gorm.io/gorm"
)

type SellRequest struct {
	CustomerID    *uint             `json:"customer_id"` // Opcional (consumidor final)
	BudgetID      *uint             `json:"budget_id"`   // Opcional (si viene de un presupuesto)
	PaymentMethod string            `json:"payment_method"`
	Items         []SellItemRequest `json:"items" binding:"required,min=1,dive"`
}

type SellItemRequest struct {
	ProductID uint     `json:"product_id" binding:"required"`
	Quantity  int      `json:"quantity" binding:"required,gt=0"`
	Price     *float64 `json:"price" binding:"omitempty,gt=0"` // Opcional: permite precio manual/descuento en mostrador
}

func (r SellRequest) ToModel() (models.Sell, error) {
	paymentMethod := r.PaymentMethod
	if paymentMethod == "" {
		paymentMethod = "cash"
	}

	items := make([]models.SellItem, 0, len(r.Items))
	for _, item := range r.Items {
		items = append(items, models.SellItem{
			ProductID: item.ProductID,
			Quantity:  item.Quantity,
			Price:     0, // Lo completa el Service desde PriceList activo
			UnitCost:  0, // Lo completa el Service desde PriceList activo
		})
	}

	return models.Sell{
		CustomerID:    r.CustomerID,
		BudgetID:      r.BudgetID,
		PaymentMethod: paymentMethod,
		Total:         0, // Lo calcula el Service al sumar Price * Quantity
		Items:         items,
	}, nil
}

func (r SellRequest) Validate(db *gorm.DB) error {
	// Validar cliente solo si fue enviado
	if r.CustomerID != nil {
		var customer models.Customer
		if err := db.First(&customer, *r.CustomerID).Error; err != nil {
			return fmt.Errorf("cliente con ID %d no encontrado", *r.CustomerID)
		}
	}

	// Validar presupuesto solo si fue enviado
	if r.BudgetID != nil {
		var budget models.Budget
		if err := db.First(&budget, *r.BudgetID).Error; err != nil {
			return fmt.Errorf("presupuesto con ID %d no encontrado", *r.BudgetID)
		}
	}

	// Validar productos en una sola query y evitar duplicados en el carrito
	productIDs := make([]uint, 0, len(r.Items))
	seen := make(map[uint]bool)
	for _, item := range r.Items {
		if seen[item.ProductID] {
			return fmt.Errorf("el producto con ID %d está duplicado en la venta", item.ProductID)
		}
		seen[item.ProductID] = true
		productIDs = append(productIDs, item.ProductID)
	}

	var count int64
	if err := db.Model(&models.Product{}).Where("id IN ?", productIDs).Count(&count).Error; err != nil {
		return err
	}
	if int(count) != len(productIDs) {
		return fmt.Errorf("uno o más productos enviados no existen")
	}

	return nil
}
