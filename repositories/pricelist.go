package repositories

import (
	"libreria/models"
	"time"

	"gorm.io/gorm"
)

type PriceListRepository interface {
	Create(price *models.PriceList) error
	DeactivateByProductID(productID uint) error
	FindCurrentByProductID(productID uint, at time.Time) (models.PriceList, error)
	FindAllCurrent(at time.Time) ([]models.PriceList, error)
	WithTx(tx *gorm.DB) PriceListRepository
}

type priceListRepository struct {
	db *gorm.DB
}

func NewPriceListRepository(db *gorm.DB) PriceListRepository {
	return &priceListRepository{db: db}
}

func (r *priceListRepository) WithTx(tx *gorm.DB) PriceListRepository {
	return &priceListRepository{db: tx}
}

func (r *priceListRepository) Create(price *models.PriceList) error {
	return r.db.Create(price).Error
}

func (r *priceListRepository) DeactivateByProductID(productID uint) error {
	return r.db.Model(&models.PriceList{}).
		Where("product_id = ? AND is_active = ?", productID, true).
		Update("is_active", false).Error
}

func (r *priceListRepository) FindCurrentByProductID(productID uint, at time.Time) (models.PriceList, error) {
	var price models.PriceList
	err := r.db.
		Preload("Product").
		Where("product_id = ? AND is_active = ? AND effective_at <= ?", productID, true, at).
		Order("effective_at DESC").
		Order("id DESC").
		First(&price).Error
	return price, err
}

func (r *priceListRepository) FindAllCurrent(at time.Time) ([]models.PriceList, error) {
	var prices []models.PriceList
	err := r.db.
		Preload("Product").
		Where("is_active = ? AND effective_at <= ?", true, at).
		Order("product_id ASC, effective_at DESC, id DESC").
		Find(&prices).Error
	return prices, err
}
