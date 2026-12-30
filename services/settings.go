package services

import (
	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
)

type SettingsService interface {
	GetSettings() (models.StoreSettings, error)
	UpdateSettings(request requests.StoreSettingsRequest) (models.StoreSettings, error)
}

type settingsService struct {
	repo repositories.SettingsRepository
}

func NewSettingsService(repo repositories.SettingsRepository) SettingsService {
	return &settingsService{repo: repo}
}

func (s *settingsService) GetSettings() (models.StoreSettings, error) {
	return s.repo.GetOrCreate()
}

func (s *settingsService) UpdateSettings(request requests.StoreSettingsRequest) (models.StoreSettings, error) {
	if err := request.Validate(); err != nil {
		return models.StoreSettings{}, err
	}
	settings, err := s.repo.GetOrCreate()
	if err != nil {
		return models.StoreSettings{}, err
	}
	updated := request.ToModel()
	if updated.StoreName != "" {
		settings.StoreName = updated.StoreName
	}
	settings.Phone = updated.Phone
	settings.Address = updated.Address
	settings.FooterNote = updated.FooterNote
	settings.BudgetValidityDays = updated.BudgetValidityDays
	settings.LowStockThreshold = updated.LowStockThreshold
	settings.DefaultProfitMargin = updated.DefaultProfitMargin
	if err := s.repo.Save(&settings); err != nil {
		return models.StoreSettings{}, err
	}
	return settings, nil
}
