package repositories

import (
	"libreria/models"

	"gorm.io/gorm"
)

type PurchaseRepository interface {
	Create(purchase *models.Purchase) error
	FindByProductID(productID uint) ([]models.Purchase, error)
	FindByID(purchaseID uint64) (models.Purchase, error)
	Delete(purchaseID uint64) error
	WithTx(tx *gorm.DB) PurchaseRepository
}

type purchaseRepository struct {
	db *gorm.DB
}

func NewPurchaseRepository(db *gorm.DB) PurchaseRepository {
	return &purchaseRepository{db: db}
}

func (r *purchaseRepository) WithTx(tx *gorm.DB) PurchaseRepository {
	return &purchaseRepository{db: tx}
}

func (r *purchaseRepository) Create(purchase *models.Purchase) error {
	return r.db.Create(purchase).Error
}

func (r *purchaseRepository) FindByProductID(productID uint) ([]models.Purchase, error) {
	var purchases []models.Purchase
	err := r.db.
		Joins("JOIN purchase_items ON purchase_items.purchase_id = purchases.id").
		Where("purchase_items.product_id = ? AND purchase_items.deleted_at IS NULL", productID).
		Preload("Supplier").
		Preload("Items", "product_id = ?", productID). // Trae solo el renglón de ese producto (sacá el 2do arg si querés la factura entera)
		Preload("Items.Product").
		Order("purchases.created_at DESC"). // DESC te deja la compra más reciente arriba
		Distinct().
		Find(&purchases).Error

	return purchases, err
}

func (r *purchaseRepository) FindByID(purchaseID uint64) (models.Purchase, error) {
	var purchase models.Purchase
	err := r.db.
		Preload("Supplier").
		Preload("Items").
		Preload("Items.Product").
		First(&purchase, purchaseID).Error
	return purchase, err
}

func (r *purchaseRepository) Delete(purchaseID uint64) error {
	if err := r.db.Where("purchase_id = ?", purchaseID).Delete(&models.PurchaseItem{}).Error; err != nil {
		return err
	}
	return r.db.Delete(&models.Purchase{}, purchaseID).Error
}
