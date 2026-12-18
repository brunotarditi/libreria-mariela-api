package models

import "gorm.io/gorm"

type Sell struct {
	gorm.Model
	CustomerID    *uint      `json:"customer_id"`
	Customer      *Customer  `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	BudgetID      *uint      `json:"budget_id"`
	PaymentMethod string     `gorm:"type:varchar(30);default:'cash'" json:"payment_method"`
	Total         float64    `gorm:"type:decimal(12,2);not null" json:"total"`
	Items         []SellItem `gorm:"foreignKey:SellID" json:"items"`
}

type SellItem struct {
	gorm.Model
	SellID    uint    `gorm:"not null;index" json:"sell_id"`
	ProductID uint    `gorm:"not null" json:"product_id"`
	Product   Product `gorm:"foreignKey:ProductID" json:"product"`
	Quantity  int     `gorm:"not null" json:"quantity"`
	Price     float64 `gorm:"type:decimal(10,2);not null" json:"price"`
	UnitCost  float64 `gorm:"type:decimal(10,2);not null" json:"unit_cost"` // Costo vigente ese día (para métricas)
}
