package requests

import (
	"fmt"
	"strings"
)

type AIImportedItem struct {
	Name              string  `json:"name" binding:"required,min=1,max=65"`
	Code              string  `json:"code" binding:"max=20"`
	Sku               string  `json:"sku" binding:"max=20"`
	Description       string  `json:"description" binding:"max=150"`
	BrandName         string  `json:"brand_name" binding:"max=65"`
	CategoryName      string  `json:"category_name" binding:"max=65"`
	Cost              float64 `json:"cost" binding:"gte=0"`
	ProfitMargin      float64 `json:"profit_margin" binding:"gte=0"`
	SalePrice         float64 `json:"sale_price" binding:"gte=0"`
	ExistingProductID *uint   `json:"existing_product_id"`
	Action            string  `json:"action" binding:"required,oneof=create update_price"`
}

type AICommitRequest struct {
	Items []AIImportedItem `json:"items" binding:"required,min=1,dive"`
}

func (r AICommitRequest) Validate() error {
	if len(r.Items) == 0 {
		return fmt.Errorf("items debe contener al menos un producto")
	}
	for index, item := range r.Items {
		if strings.TrimSpace(item.Name) == "" {
			return fmt.Errorf("el nombre del ítem %d es obligatorio", index+1)
		}
		if item.Cost < 0 || item.SalePrice < 0 || item.ProfitMargin < 0 {
			return fmt.Errorf("costo, precio y margen del ítem %d deben ser mayores o iguales a cero", index+1)
		}
		if item.Action != "create" && item.Action != "update_price" {
			return fmt.Errorf("acción no válida para el ítem %d", index+1)
		}
	}
	return nil
}
