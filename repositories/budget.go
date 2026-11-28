package repositories

import (
	"libreria/models"

	"gorm.io/gorm"
)

type BudgetRepository interface {
	FindAll() ([]models.Budget, error)
	FindByID(id uint) (models.Budget, error)
	Create(budget *models.Budget) error
	Delete(id uint) error
}

type budgetRepository struct {
	db *gorm.DB
}

func NewBudgetRepository(db *gorm.DB) BudgetRepository {
	return &budgetRepository{db: db}
}

func (r *budgetRepository) FindAll() ([]models.Budget, error) {
	var budgets []models.Budget
	err := r.db.Order("created_at DESC").Find(&budgets).Error
	return budgets, err
}

func (r *budgetRepository) FindByID(id uint) (models.Budget, error) {
	var budget models.Budget
	err := r.db.First(&budget, id).Error
	return budget, err
}

func (r *budgetRepository) Create(budget *models.Budget) error {
	return r.db.Create(budget).Error
}

func (r *budgetRepository) Delete(id uint) error {
	result := r.db.Delete(&models.Budget{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
