package models

import (
	"gorm.io/gorm"
)

type Purchase struct {
	gorm.Model
	SupplierID    uint           `gorm:"not null" json:"supplier_id"`
	Supplier      Supplier       `gorm:"foreignKey:SupplierID" json:"supplier"`
	InvoiceNumber string         `gorm:"type:varchar(50)" json:"invoice_number"`
	PaymentMethod string         `gorm:"type:varchar(30);default:'cash'" json:"payment_method"`
	Total         float64        `gorm:"type:decimal(12,2);not null" json:"total"`
	Items         []PurchaseItem `gorm:"foreignKey:PurchaseID" json:"items"`
}

type PurchaseItem struct {
	gorm.Model
	PurchaseID     uint    `gorm:"not null;index" json:"purchase_id"`
	ProductID      uint    `gorm:"not null" json:"product_id"`
	Product        Product `gorm:"foreignKey:ProductID" json:"product"`
	Quantity       int     `gorm:"not null" json:"quantity"`
	Cost           float64 `gorm:"type:decimal(10,2);not null" json:"cost"`
	SuggestedPrice float64 `gorm:"-" json:"suggested_price,omitempty"`
}
