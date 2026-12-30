package services

import (
	"fmt"
	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
	"strings"

	"gorm.io/gorm"
)

type RestockLowStockProduct struct {
	ProductID    uint   `json:"product_id"`
	ProductName  string `json:"product_name"`
	SKU          string `json:"sku"`
	CurrentStock int    `json:"current_stock"`
}

type RestockService interface {
	FindAll(status string) ([]models.RestockList, error)
	FindLowStock() ([]RestockLowStockProduct, error)
	FindByID(id uint64) (models.RestockList, error)
	Create(request requests.RestockListRequest) (models.RestockList, error)
	Update(id uint64, request requests.RestockListRequest) (models.RestockList, error)
	ToggleItem(id, itemID uint64, request requests.ToggleRestockItemRequest) (models.RestockList, error)
	ConvertToPurchase(id uint64, request requests.ConvertRestockToPurchaseRequest) (models.Purchase, models.RestockList, int, error)
	Delete(id uint64) error
}

type restockService struct {
	db           *gorm.DB
	repo         repositories.RestockRepository
	purchaseSvc  PurchaseTransactionService
	settingsRepo repositories.SettingsRepository
}

func NewRestockService(db *gorm.DB, repo repositories.RestockRepository, purchaseSvc PurchaseTransactionService, settingsRepo ...repositories.SettingsRepository) RestockService {
	var sr repositories.SettingsRepository
	if len(settingsRepo) > 0 {
		sr = settingsRepo[0]
	}
	return &restockService{db: db, repo: repo, purchaseSvc: purchaseSvc, settingsRepo: sr}
}

func (s *restockService) FindAll(status string) ([]models.RestockList, error) {
	if status != "" && status != "open" && status != "completed" {
		return nil, fmt.Errorf("status debe ser open o completed")
	}
	return s.repo.FindAll(status)
}

func (s *restockService) FindLowStock() ([]RestockLowStockProduct, error) {
	threshold := 5
	if s.settingsRepo != nil {
		if settings, err := s.settingsRepo.Find(); err == nil {
			threshold = settings.LowStockThreshold
		}
	}
	stocks, err := s.repo.FindLowStock(threshold)
	if err != nil {
		return nil, err
	}
	result := make([]RestockLowStockProduct, 0, len(stocks))
	for _, stock := range stocks {
		result = append(result, RestockLowStockProduct{
			ProductID:    stock.ProductID,
			ProductName:  stock.Product.Name,
			SKU:          stock.Product.Sku,
			CurrentStock: stock.Quantity,
		})
	}
	return result, nil
}

func (s *restockService) FindByID(id uint64) (models.RestockList, error) {
	return s.repo.FindByID(id)
}

func (s *restockService) Create(request requests.RestockListRequest) (models.RestockList, error) {
	if err := request.Validate(s.db); err != nil {
		return models.RestockList{}, err
	}
	list := request.ToModel()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		return s.repo.WithTx(tx).Create(&list)
	})
	if err != nil {
		return models.RestockList{}, err
	}
	return s.repo.FindByID(uint64(list.ID))
}

func (s *restockService) Update(id uint64, request requests.RestockListRequest) (models.RestockList, error) {
	if err := request.Validate(s.db); err != nil {
		return models.RestockList{}, err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithTx(tx)
		list, err := repo.FindByID(id)
		if err != nil {
			return err
		}
		if list.Status == "completed" {
			return fmt.Errorf("no se puede modificar una lista ya completada")
		}
		if err := repo.DeleteItems(list.ID); err != nil {
			return err
		}

		updated := request.ToModel()
		if strings.TrimSpace(request.Title) != "" {
			list.Title = strings.TrimSpace(request.Title)
		}
		if request.SupplierID != nil {
			list.SupplierID = request.SupplierID
		}
		list.Notes = updated.Notes
		list.Items = nil
		if err := repo.Save(&list); err != nil {
			return err
		}
		for i := range updated.Items {
			updated.Items[i].RestockListID = list.ID
			if err := tx.Create(&updated.Items[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return models.RestockList{}, err
	}
	return s.repo.FindByID(id)
}

func (s *restockService) ToggleItem(id, itemID uint64, request requests.ToggleRestockItemRequest) (models.RestockList, error) {
	if err := request.Validate(); err != nil {
		return models.RestockList{}, err
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithTx(tx)
		list, err := repo.FindByID(id)
		if err != nil {
			return err
		}
		if list.Status == "completed" {
			return fmt.Errorf("no se puede modificar una lista ya completada")
		}
		for i := range list.Items {
			item := &list.Items[i]
			if uint64(item.ID) != itemID {
				continue
			}
			if request.Checked != nil {
				item.Checked = *request.Checked
			}
			if request.Quantity != nil {
				item.Quantity = *request.Quantity
			}
			if request.EstimatedCost != nil {
				item.EstimatedCost = *request.EstimatedCost
			}
			return tx.Model(&models.RestockItem{}).Where("id = ?", item.ID).
				Updates(map[string]interface{}{
					"checked": item.Checked, "quantity": item.Quantity, "estimated_cost": item.EstimatedCost,
				}).Error
		}
		return gorm.ErrRecordNotFound
	})
	if err != nil {
		return models.RestockList{}, err
	}
	return s.repo.FindByID(id)
}

func (s *restockService) ConvertToPurchase(id uint64, request requests.ConvertRestockToPurchaseRequest) (models.Purchase, models.RestockList, int, error) {
	var purchase models.Purchase
	var completed models.RestockList
	skippedCustomItems := 0

	err := s.db.Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithTx(tx)
		list, err := repo.FindByID(id)
		if err != nil {
			return err
		}
		if list.Status == "completed" {
			return fmt.Errorf("la lista ya fue convertida en una compra")
		}

		supplierID := list.SupplierID
		if request.SupplierID != nil {
			supplierID = request.SupplierID
		}
		if supplierID == nil {
			return fmt.Errorf("supplier_id es obligatorio si la lista no tiene proveedor")
		}

		purchaseItems := make([]requests.PurchaseItemRequest, 0, len(list.Items))
		for _, item := range list.Items {
			if !item.Checked {
				continue
			}
			if item.ProductID == nil {
				skippedCustomItems++
				continue
			}
			if item.Quantity <= 0 || item.EstimatedCost <= 0 {
				continue
			}
			purchaseItems = append(purchaseItems, requests.PurchaseItemRequest{
				ProductID: *item.ProductID,
				Quantity:  item.Quantity,
				Cost:      item.EstimatedCost,
			})
		}
		if len(purchaseItems) == 0 {
			return fmt.Errorf("no hay ítems marcados válidos para convertir")
		}

		paymentMethod := strings.TrimSpace(request.PaymentMethod)
		if paymentMethod == "" {
			paymentMethod = "cash"
		}
		purchase, err = s.purchaseSvc.CreatePurchaseInTransaction(requests.PurchaseRequest{
			SupplierID:    *supplierID,
			PaymentMethod: paymentMethod,
			InvoiceNumber: request.InvoiceNumber,
			Items:         purchaseItems,
		}, tx)
		if err != nil {
			return err
		}
		purchaseID := purchase.ID
		list.Status = "completed"
		list.PurchaseID = &purchaseID
		if err := repo.Save(&list); err != nil {
			return err
		}
		completed, err = repo.FindByID(id)
		return err
	})
	if err != nil {
		return models.Purchase{}, models.RestockList{}, 0, err
	}
	return purchase, completed, skippedCustomItems, nil
}

func (s *restockService) Delete(id uint64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		repo := s.repo.WithTx(tx)
		list, err := repo.FindByID(id)
		if err != nil {
			return err
		}
		if err := repo.DeleteItems(list.ID); err != nil {
			return err
		}
		return repo.Delete(list.ID)
	})
}
