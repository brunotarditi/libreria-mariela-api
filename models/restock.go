package models

import "gorm.io/gorm"

type RestockList struct {
	gorm.Model
	Title      string        `gorm:"type:varchar(100);not null;default:'Lista de reposición'" json:"title"`
	SupplierID *uint         `json:"supplier_id"`
	Supplier   *Supplier     `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
	Status     string        `gorm:"type:varchar(20);not null;default:'open'" json:"status"`
	Notes      string        `gorm:"type:varchar(255);default:''" json:"notes"`
	PurchaseID *uint         `json:"purchase_id"`
	Items      []RestockItem `gorm:"foreignKey:RestockListID" json:"items"`
}

type RestockItem struct {
	gorm.Model
	RestockListID uint     `gorm:"not null;index" json:"restock_list_id"`
	ProductID     *uint    `json:"product_id"`
	Product       *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	CustomName    string   `gorm:"type:varchar(120);not null;default:''" json:"custom_name"`
	Quantity      int      `gorm:"not null;default:1" json:"quantity"`
	EstimatedCost float64  `gorm:"type:decimal(10,2);not null;default:0" json:"estimated_cost"`
	Checked       bool     `gorm:"not null;default:false" json:"checked"`
	Note          string   `gorm:"type:varchar(150);default:''" json:"note"`
}
