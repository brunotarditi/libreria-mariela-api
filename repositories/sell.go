package repositories

import (
	"libreria/models"

	"gorm.io/gorm"
)

type SellRepository interface {
	Create(sell *models.Sell) error
	FindByID(id uint64) (*models.Sell, error)
	Delete(id uint64) error
	WithTx(tx *gorm.DB) SellRepository
}

type sellRepository struct {
	db *gorm.DB
}

func NewSellRepository(db *gorm.DB) SellRepository {
	return &sellRepository{db: db}
}

func (r *sellRepository) WithTx(tx *gorm.DB) SellRepository {
	return &sellRepository{db: tx}
}

func (r *sellRepository) Create(Sell *models.Sell) error {
	return r.db.Create(Sell).Error
}

func (r *sellRepository) FindByID(id uint64) (*models.Sell, error) {
	var sell models.Sell
	err := r.db.
		Preload("Customer").
		Preload("Items.Product"). // Trae los ítems y los datos del producto en una sola consulta
		First(&sell, id).Error
	return &sell, err
}

func (r *sellRepository) Delete(id uint64) error {
	if err := r.db.Where("sell_id = ?", id).Delete(&models.SellItem{}).Error; err != nil {
		return err
	}
	return r.db.Delete(&models.Sell{}, id).Error
}
