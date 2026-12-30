package requests

import (
	"fmt"
	"libreria/models"

	"gorm.io/gorm"
)

type PurchaseRequest struct {
	SupplierID    uint                  `json:"supplier_id" binding:"required"`
	InvoiceNumber string                `json:"invoice_number"` // Opcional
	PaymentMethod string                `json:"payment_method"` // Opcional (informativo, default "cash")
	Items         []PurchaseItemRequest `json:"items" binding:"required,min=1,dive"`
}

type PurchaseItemRequest struct {
	ProductID uint     `json:"product_id" binding:"required"`
	Cost      float64  `json:"cost" binding:"required,gt=0"`
	Quantity  int      `json:"quantity" binding:"required,gt=0"`
	SalePrice *float64 `json:"sale_price" binding:"omitempty,gt=0"` // Opcional: fija o actualiza el precio de venta en el mismo paso
}

func (r PurchaseRequest) ToModel() (models.Purchase, error) {
	paymentMethod := r.PaymentMethod
	if paymentMethod == "" {
		paymentMethod = "cash"
	}

	var total float64
	items := make([]models.PurchaseItem, 0, len(r.Items))

	for _, item := range r.Items {
		total += item.Cost * float64(item.Quantity)
		items = append(items, models.PurchaseItem{
			ProductID: item.ProductID,
			Cost:      item.Cost,
			Quantity:  item.Quantity,
		})
	}

	return models.Purchase{
		SupplierID:    r.SupplierID,
		InvoiceNumber: r.InvoiceNumber,
		PaymentMethod: paymentMethod,
		Total:         total,
		Items:         items,
	}, nil
}

func (r PurchaseRequest) Validate(db *gorm.DB) error {
	return r.validate(db, false)
}

func (r PurchaseRequest) ValidateAllowDuplicateProducts(db *gorm.DB) error {
	return r.validate(db, true)
}

func (r PurchaseRequest) validate(db *gorm.DB, allowDuplicateProducts bool) error {
	var supplier models.Supplier
	if err := db.First(&supplier, r.SupplierID).Error; err != nil {
		return fmt.Errorf("proveedor con ID %d no encontrado", r.SupplierID)
	}

	// Validar que existan todos los productos en una sola consulta
	productIDs := make([]uint, 0, len(r.Items))
	seen := make(map[uint]bool)
	for _, item := range r.Items {
		if seen[item.ProductID] {
			if !allowDuplicateProducts {
				return fmt.Errorf("el producto con ID %d está duplicado en la compra", item.ProductID)
			}
			continue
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
