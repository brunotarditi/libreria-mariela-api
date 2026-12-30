package requests

import (
	"fmt"
	"strings"

	"libreria/models"
)

type StoreSettingsRequest struct {
	StoreName           string   `json:"store_name" binding:"omitempty,max=100"`
	Phone               string   `json:"phone" binding:"omitempty,max=50"`
	Address             string   `json:"address" binding:"omitempty,max=180"`
	FooterNote          string   `json:"footer_note" binding:"omitempty,max=255"`
	BudgetValidityDays  *int     `json:"budget_validity_days"`
	LowStockThreshold   *int     `json:"low_stock_threshold"`
	DefaultProfitMargin *float64 `json:"default_profit_margin"`
}

func (r StoreSettingsRequest) Validate() error {
	if r.BudgetValidityDays == nil || *r.BudgetValidityDays < 1 {
		return fmt.Errorf("budget_validity_days debe ser al menos 1")
	}
	if r.LowStockThreshold == nil || *r.LowStockThreshold < 0 {
		return fmt.Errorf("low_stock_threshold no puede ser negativo")
	}
	if r.DefaultProfitMargin == nil || *r.DefaultProfitMargin < 0 || *r.DefaultProfitMargin > 100 {
		return fmt.Errorf("default_profit_margin debe estar entre 0 y 100")
	}
	return nil
}

func (r StoreSettingsRequest) ToModel() models.StoreSettings {
	return models.StoreSettings{
		StoreName:           strings.TrimSpace(r.StoreName),
		Phone:               strings.TrimSpace(r.Phone),
		Address:             strings.TrimSpace(r.Address),
		FooterNote:          strings.TrimSpace(r.FooterNote),
		BudgetValidityDays:  *r.BudgetValidityDays,
		LowStockThreshold:   *r.LowStockThreshold,
		DefaultProfitMargin: *r.DefaultProfitMargin,
	}
}
