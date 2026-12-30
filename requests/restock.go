package requests

import (
	"fmt"
	"strings"

	"libreria/models"

	"gorm.io/gorm"
)

type RestockListRequest struct {
	Title      string               `json:"title" binding:"omitempty,max=100"`
	SupplierID *uint                `json:"supplier_id"`
	Notes      string               `json:"notes" binding:"omitempty,max=255"`
	Items      []RestockItemRequest `json:"items" binding:"omitempty,dive"`
}

type RestockItemRequest struct {
	ProductID     *uint   `json:"product_id"`
	CustomName    string  `json:"custom_name" binding:"omitempty,max=120"`
	Quantity      int     `json:"quantity" binding:"required,gte=1"`
	EstimatedCost float64 `json:"estimated_cost" binding:"gte=0"`
	Checked       bool    `json:"checked"`
	Note          string  `json:"note" binding:"omitempty,max=150"`
}

type ToggleRestockItemRequest struct {
	Checked       *bool    `json:"checked"`
	Quantity      *int     `json:"quantity" binding:"omitempty,gte=1"`
	EstimatedCost *float64 `json:"estimated_cost" binding:"omitempty,gte=0"`
}

type ConvertRestockToPurchaseRequest struct {
	SupplierID    *uint  `json:"supplier_id"`
	PaymentMethod string `json:"payment_method" binding:"omitempty,max=30"`
	InvoiceNumber string `json:"invoice_number" binding:"omitempty,max=50"`
}

func (r RestockListRequest) Validate(db *gorm.DB) error {
	if r.SupplierID != nil {
		var supplier models.Supplier
		if err := db.First(&supplier, *r.SupplierID).Error; err != nil {
			return fmt.Errorf("proveedor con ID %d no encontrado", *r.SupplierID)
		}
	}

	productIDs := make([]uint, 0, len(r.Items))
	seen := make(map[uint]bool)
	for i, item := range r.Items {
		if item.ProductID == nil && strings.TrimSpace(item.CustomName) == "" {
			return fmt.Errorf("el ítem %d debe tener un producto o un nombre personalizado", i+1)
		}
		if item.ProductID != nil && !seen[*item.ProductID] {
			seen[*item.ProductID] = true
			productIDs = append(productIDs, *item.ProductID)
		}
	}

	if len(productIDs) > 0 {
		var count int64
		if err := db.Model(&models.Product{}).Where("id IN ?", productIDs).Count(&count).Error; err != nil {
			return err
		}
		if int(count) != len(productIDs) {
			return fmt.Errorf("uno o más productos enviados no existen")
		}
	}
	return nil
}

func (r RestockListRequest) ToModel() models.RestockList {
	title := strings.TrimSpace(r.Title)
	if title == "" {
		title = "Lista de reposición"
	}
	items := make([]models.RestockItem, 0, len(r.Items))
	for _, item := range r.Items {
		items = append(items, models.RestockItem{
			ProductID:     item.ProductID,
			CustomName:    strings.TrimSpace(item.CustomName),
			Quantity:      item.Quantity,
			EstimatedCost: item.EstimatedCost,
			Checked:       item.Checked,
			Note:          item.Note,
		})
	}
	return models.RestockList{
		Title:      title,
		SupplierID: r.SupplierID,
		Notes:      r.Notes,
		Items:      items,
	}
}

func (r ToggleRestockItemRequest) Validate() error {
	if r.Checked == nil && r.Quantity == nil && r.EstimatedCost == nil {
		return fmt.Errorf("debe enviar al menos un campo para actualizar")
	}
	return nil
}
