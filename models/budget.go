package models

import (
	"gorm.io/gorm"
)

type BudgetItem struct {
	ProductName string  `json:"product_name"`
	Quantity    int     `json:"quantity"`
	UnitPrice   float64 `json:"unit_price"`
	Subtotal    float64 `json:"subtotal"`
}

type Budget struct {
	gorm.Model
	ClientName  string       `gorm:"type:varchar(100);not null" json:"client_name"`
	Description string       `gorm:"type:text" json:"description"`
	Total       float64      `gorm:"type:decimal(12,2);default:0" json:"total"`
	Items       []BudgetItem `gorm:"type:jsonb;serializer:json" json:"items"`
}
