package repositories

import (
	"errors"
	"libreria/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ProductStockRepository interface {
	Create(stock *models.ProductStock) error
	AddQuantity(productID uint, quantity int) (models.ProductStock, error)
	DecrementQuantity(productID uint, quantity int) (models.ProductStock, error)
	FindByID(id uint) (models.ProductStock, error)
	Update(productstock *models.ProductStock) error
	WithTx(tx *gorm.DB) ProductStockRepository
}

var ErrInsufficientStock = errors.New("insufficient stock")
var ErrInvalidStockQuantity = errors.New("stock quantity must be positive")

type productStockRepository struct {
	db *gorm.DB
}

func NewProductStockRepository(db *gorm.DB) ProductStockRepository {
	return &productStockRepository{db: db}
}

func (r *productStockRepository) WithTx(tx *gorm.DB) ProductStockRepository {
	return &productStockRepository{db: tx}
}

func (r *productStockRepository) Create(productstock *models.ProductStock) error {
	return r.db.Create(productstock).Error
}

func (r *productStockRepository) AddQuantity(productID uint, quantity int) (models.ProductStock, error) {
	if quantity <= 0 {
		return models.ProductStock{}, ErrInvalidStockQuantity
	}
	stock := models.ProductStock{ProductID: productID, Quantity: quantity}
	err := r.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "product_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"quantity": gorm.Expr("product_stocks.quantity + EXCLUDED.quantity"),
		}),
	}).Create(&stock).Error
	if err != nil {
		return models.ProductStock{}, err
	}
	return r.FindByID(productID)
}

func (r *productStockRepository) DecrementQuantity(productID uint, quantity int) (models.ProductStock, error) {
	if quantity <= 0 {
		return models.ProductStock{}, ErrInvalidStockQuantity
	}
	result := r.db.Model(&models.ProductStock{}).
		Where("product_id = ? AND quantity >= ?", productID, quantity).
		UpdateColumn("quantity", gorm.Expr("quantity - ?", quantity))
	if result.Error != nil {
		return models.ProductStock{}, result.Error
	}
	if result.RowsAffected == 0 {
		return models.ProductStock{}, ErrInsufficientStock
	}
	return r.FindByID(productID)
}

func (r *productStockRepository) FindByID(id uint) (models.ProductStock, error) {
	var stock models.ProductStock
	err := r.db.Where("product_id = ?", id).First(&stock).Error
	return stock, err
}

func (r *productStockRepository) Update(productstock *models.ProductStock) error {
	return r.db.Save(productstock).Error
}
