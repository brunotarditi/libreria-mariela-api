package requests

import (
	"fmt"
	"libreria/models"
	"time"

	"gorm.io/gorm"
)

type PriceListRequest struct {
	ProductID uint     `json:"product_id" binding:"required"`
	Cost      *float64 `json:"cost" binding:"omitempty,gte=0"`
	Price     *float64 `json:"price" binding:"omitempty,gt=0"`
}

func (r PriceListRequest) ToModel() (models.PriceList, error) {
	var cost, price float64
	if r.Cost != nil {
		cost = *r.Cost
	}
	if r.Price != nil {
		price = *r.Price
	}
	priceList := models.PriceList{
		ProductID:   r.ProductID,
		Cost:        cost,
		Price:       price,
		EffectiveAt: time.Now(),
		IsActive:    true,
	}

	return priceList, nil
}

func (r PriceListRequest) UpdateModel(existing models.PriceList) (models.PriceList, error) {
	if r.Cost != nil {
		existing.Cost = *r.Cost
	}
	if r.Price != nil {
		existing.Price = *r.Price
	}
	existing.EffectiveAt = time.Now()
	existing.IsActive = true
	return existing, nil
}

func (r PriceListRequest) Validate(db *gorm.DB) error {
	if r.Price == nil && (r.Cost == nil || *r.Cost <= 0) {
		return fmt.Errorf("debés enviar un precio de venta (price) o un costo mayor a 0 (cost) para calcularlo con el margen")
	}
	var product models.Product
	if err := db.First(&product, r.ProductID).Error; err != nil {
		return fmt.Errorf("producto con ID %d no encontrado", r.ProductID)
	}
	return nil
}
