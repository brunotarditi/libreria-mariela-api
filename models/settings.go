package models

import "gorm.io/gorm"

type StoreSettings struct {
	gorm.Model
	StoreName           string  `gorm:"type:varchar(100);not null;default:'Librería Mariela'" json:"store_name"`
	Phone               string  `gorm:"type:varchar(50);not null;default:''" json:"phone"`
	Address             string  `gorm:"type:varchar(180);not null;default:''" json:"address"`
	FooterNote          string  `gorm:"type:varchar(255);not null;default:'Gracias por su consulta.'" json:"footer_note"`
	BudgetValidityDays  int     `gorm:"not null;default:15" json:"budget_validity_days"`
	LowStockThreshold   int     `gorm:"not null;default:5" json:"low_stock_threshold"`
	DefaultProfitMargin float64 `gorm:"type:decimal(5,2);not null;default:30" json:"default_profit_margin"`
}

func DefaultStoreSettings() StoreSettings {
	return StoreSettings{
		Model:               gorm.Model{ID: 1},
		StoreName:           "Librería Mariela",
		Phone:               "",
		Address:             "",
		FooterNote:          "Gracias por su consulta.",
		BudgetValidityDays:  15,
		LowStockThreshold:   5,
		DefaultProfitMargin: 30,
	}
}
