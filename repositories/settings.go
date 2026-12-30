package repositories

import (
	"libreria/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SettingsRepository interface {
	WithTx(tx *gorm.DB) SettingsRepository
	Find() (models.StoreSettings, error)
	GetOrCreate() (models.StoreSettings, error)
	Save(settings *models.StoreSettings) error
}

type settingsRepository struct {
	db *gorm.DB
}

func NewSettingsRepository(db *gorm.DB) SettingsRepository {
	return &settingsRepository{db: db}
}

func (r *settingsRepository) WithTx(tx *gorm.DB) SettingsRepository {
	return &settingsRepository{db: tx}
}

func (r *settingsRepository) Find() (models.StoreSettings, error) {
	var settings models.StoreSettings
	err := r.db.First(&settings, 1).Error
	return settings, err
}

func (r *settingsRepository) GetOrCreate() (models.StoreSettings, error) {
	settings := models.DefaultStoreSettings()
	if err := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&settings).Error; err != nil {
		return models.StoreSettings{}, err
	}
	return r.Find()
}

func (r *settingsRepository) Save(settings *models.StoreSettings) error {
	settings.ID = 1
	return r.db.Omit("CreatedAt", "DeletedAt").Save(settings).Error
}
