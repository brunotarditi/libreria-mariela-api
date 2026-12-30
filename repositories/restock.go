package repositories

import (
	"libreria/models"

	"gorm.io/gorm"
)

type RestockRepository interface {
	WithTx(tx *gorm.DB) RestockRepository
	FindAll(status string) ([]models.RestockList, error)
	FindLowStock(threshold int) ([]models.ProductStock, error)
	FindByID(id uint64) (models.RestockList, error)
	Create(list *models.RestockList) error
	Save(list *models.RestockList) error
	DeleteItems(listID uint) error
	Delete(listID uint) error
}

type restockRepository struct {
	db *gorm.DB
}

func NewRestockRepository(db *gorm.DB) RestockRepository {
	return &restockRepository{db: db}
}

func (r *restockRepository) WithTx(tx *gorm.DB) RestockRepository {
	return &restockRepository{db: tx}
}

func (r *restockRepository) FindAll(status string) ([]models.RestockList, error) {
	var lists []models.RestockList
	query := r.db.Preload("Supplier").Preload("Items").Preload("Items.Product")
	if status != "" {
		query = query.Where("status = ?", status)
	}
	err := query.Order("created_at DESC").Find(&lists).Error
	return lists, err
}

func (r *restockRepository) FindLowStock(threshold int) ([]models.ProductStock, error) {
	var stocks []models.ProductStock
	err := r.db.
		Preload("Product").
		Where("quantity <= ?", threshold).
		Find(&stocks).Error
	return stocks, err
}

func (r *restockRepository) FindByID(id uint64) (models.RestockList, error) {
	var list models.RestockList
	err := r.db.
		Preload("Supplier").
		Preload("Items").
		Preload("Items.Product").
		First(&list, id).Error
	return list, err
}

func (r *restockRepository) Create(list *models.RestockList) error {
	return r.db.Create(list).Error
}

func (r *restockRepository) Save(list *models.RestockList) error {
	return r.db.Omit("Supplier", "Items").Save(list).Error
}

func (r *restockRepository) DeleteItems(listID uint) error {
	return r.db.Where("restock_list_id = ?", listID).Delete(&models.RestockItem{}).Error
}

func (r *restockRepository) Delete(listID uint) error {
	result := r.db.Delete(&models.RestockList{}, listID)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
