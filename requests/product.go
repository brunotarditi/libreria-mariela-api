package requests

import (
	"fmt"
	"libreria/models"
	"strings"

	"gorm.io/gorm"
)

type ProductRequest struct {
	Name         string  `json:"name" binding:"required,min=1,max=65"`
	Code         string  `json:"code" binding:"required,min=1,max=20"`
	Sku          string  `json:"sku" binding:"max=20"`
	ProfitMargin float64 `json:"profit_margin" binding:"required,gt=0"`
	Description  string  `json:"description"`
	CategoryID   uint    `json:"category_id" binding:"required"`
	BrandID      uint    `json:"brand_id" binding:"required"`
}

func (r ProductRequest) ToModel() (models.Product, error) {
	return models.Product{
		Name:         strings.TrimSpace(r.Name),
		Code:         strings.TrimSpace(r.Code),
		Sku:          strings.TrimSpace(r.Sku),
		ProfitMargin: r.ProfitMargin,
		CategoryID:   r.CategoryID,
		Description:  strings.TrimSpace(r.Description),
		BrandID:      r.BrandID,
	}, nil
}

func (r ProductRequest) UpdateModel(existing models.Product) (models.Product, error) {
	existing.Name = strings.TrimSpace(r.Name)
	existing.Code = strings.TrimSpace(r.Code)
	existing.Sku = strings.TrimSpace(r.Sku)
	existing.ProfitMargin = r.ProfitMargin
	existing.Description = strings.TrimSpace(r.Description)
	existing.CategoryID = r.CategoryID
	existing.BrandID = r.BrandID
	return existing, nil
}

func (r ProductRequest) Validate(db *gorm.DB) error {
	return r.validateProduct(db, 0)
}

func (r ProductRequest) ValidateUpdate(db *gorm.DB, existing models.Product) error {
	return r.validateProduct(db, existing.ID)
}

func (r ProductRequest) validateProduct(db *gorm.DB, excludeID uint) error {
	var category models.Category
	if err := db.First(&category, r.CategoryID).Error; err != nil {
		return fmt.Errorf("categoría con ID %d no encontrada", r.CategoryID)
	}
	var brand models.Brand
	if err := db.First(&brand, r.BrandID).Error; err != nil {
		return fmt.Errorf("marca con ID %d no encontrada", r.BrandID)
	}

	code := strings.TrimSpace(r.Code)
	var count int64
	query := db.Model(&models.Product{}).Where("LOWER(code) = ?", strings.ToLower(code))
	if excludeID > 0 {
		query = query.Where("id <> ?", excludeID)
	}
	if err := query.Count(&count).Error; err != nil {
		return fmt.Errorf("error validando código de producto: %w", err)
	}
	if count > 0 {
		return fmt.Errorf("ya existe un producto con el código '%s'", code)
	}

	sku := strings.TrimSpace(r.Sku)
	if sku != "" {
		skuQuery := db.Model(&models.Product{}).Where("LOWER(sku) = ?", strings.ToLower(sku))
		if excludeID > 0 {
			skuQuery = skuQuery.Where("id <> ?", excludeID)
		}
		if err := skuQuery.Count(&count).Error; err != nil {
			return fmt.Errorf("error validando SKU de producto: %w", err)
		}
		if count > 0 {
			return fmt.Errorf("ya existe un producto con el SKU '%s'", sku)
		}
	}
	return nil
}
