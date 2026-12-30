package services

import (
	"errors"
	"fmt"
	"libreria/constants"
	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
	"libreria/utils"
	"time"

	"gorm.io/gorm"
)

type PurchaseService interface {
	CreatePurchase(request requests.PurchaseRequest) (models.Purchase, error)
	DeletePurchase(id uint64) error
}

type PurchaseTransactionService interface {
	PurchaseService
	CreatePurchaseInTransaction(request requests.PurchaseRequest, tx *gorm.DB) (models.Purchase, error)
}

type purchaseService struct {
	db                   *gorm.DB
	purchaseRepo         repositories.PurchaseRepository
	priceListRepo        repositories.PriceListRepository
	productStockService  ProductStockService
	stockMovementService StockMovementService
}

func NewPurchaseService(db *gorm.DB, purchaseRepo repositories.PurchaseRepository, priceListRepo repositories.PriceListRepository, productStockService ProductStockService, stockMovementService StockMovementService) PurchaseTransactionService {
	return &purchaseService{
		db:                   db,
		purchaseRepo:         purchaseRepo,
		priceListRepo:        priceListRepo,
		productStockService:  productStockService,
		stockMovementService: stockMovementService,
	}
}

func (s *purchaseService) CreatePurchase(request requests.PurchaseRequest) (models.Purchase, error) {
	var purchase models.Purchase
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := request.Validate(tx); err != nil {
			return err
		}
		var createErr error
		purchase, createErr = s.createPurchaseInTransaction(request, tx)
		return createErr
	})
	if err != nil {
		return models.Purchase{}, err
	}
	return purchase, nil
}

func (s *purchaseService) CreatePurchaseInTransaction(request requests.PurchaseRequest, tx *gorm.DB) (models.Purchase, error) {
	if err := request.ValidateAllowDuplicateProducts(tx); err != nil {
		return models.Purchase{}, err
	}
	return s.createPurchaseInTransaction(request, tx)
}

func (s *purchaseService) createPurchaseInTransaction(request requests.PurchaseRequest, tx *gorm.DB) (models.Purchase, error) {
	purchase, err := request.ToModel()
	if err != nil {
		return models.Purchase{}, err
	}

	salePriceByProduct := make(map[uint]*float64, len(request.Items))
	for _, reqItem := range request.Items {
		salePriceByProduct[reqItem.ProductID] = reqItem.SalePrice
	}

	txPurchaseRepo := s.purchaseRepo.WithTx(tx)
	txPriceListRepo := s.priceListRepo.WithTx(tx)
	txProductStockService := s.productStockService.WithTx(tx)
	txStockMovementService := s.stockMovementService.WithTx(tx)

	productIDs := make([]uint, 0, len(purchase.Items))
	for _, item := range purchase.Items {
		productIDs = append(productIDs, item.ProductID)
	}

	var products []models.Product
	if err := tx.Where("id IN ?", productIDs).Find(&products).Error; err != nil {
		return models.Purchase{}, err
	}
	marginByProduct := make(map[uint]float64, len(products))
	for _, product := range products {
		marginByProduct[product.ID] = product.ProfitMargin
	}
	for i := range purchase.Items {
		item := &purchase.Items[i]
		margin, ok := marginByProduct[item.ProductID]
		if !ok {
			return models.Purchase{}, fmt.Errorf("producto con ID %d no encontrado", item.ProductID)
		}
		item.SuggestedPrice = utils.CalculateSuggestedSalePrice(item.Cost, margin)
	}

	if err := txPurchaseRepo.Create(&purchase); err != nil {
		return models.Purchase{}, err
	}

	now := time.Now()
	for _, item := range purchase.Items {
		if err := applyMovementFlow(
			txProductStockService,
			txStockMovementService,
			item.ProductID,
			item.Quantity,
			constants.STOCK_MOVEMENT_TYPE_IN,
			purchase.ID,
			"Nueva compra",
		); err != nil {
			return models.Purchase{}, err
		}

		if customSalePrice := salePriceByProduct[item.ProductID]; customSalePrice != nil {
			if err := txPriceListRepo.DeactivateByProductID(item.ProductID); err != nil {
				return models.Purchase{}, err
			}
			newPrice := models.PriceList{
				ProductID:   item.ProductID,
				Cost:        item.Cost,
				Price:       *customSalePrice,
				EffectiveAt: now,
				IsActive:    true,
			}
			if err := txPriceListRepo.Create(&newPrice); err != nil {
				return models.Purchase{}, err
			}
		} else {
			_, err := txPriceListRepo.FindCurrentByProductID(item.ProductID, now)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				initialPrice := models.PriceList{
					ProductID:   item.ProductID,
					Cost:        item.Cost,
					Price:       item.SuggestedPrice,
					EffectiveAt: now,
					IsActive:    true,
				}
				if err := txPriceListRepo.Create(&initialPrice); err != nil {
					return models.Purchase{}, err
				}
			} else if err != nil {
				return models.Purchase{}, err
			}
		}
	}
	return purchase, nil
}

func (s *purchaseService) DeletePurchase(id uint64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		txPurchaseRepo := s.purchaseRepo.WithTx(tx)
		txProductStockService := s.productStockService.WithTx(tx)
		txStockMovementService := s.stockMovementService.WithTx(tx)

		purchase, err := txPurchaseRepo.FindByID(id)
		if err != nil {
			return err
		}

		for _, item := range purchase.Items {
			if err := applyMovementFlow(
				txProductStockService,
				txStockMovementService,
				item.ProductID,
				item.Quantity,
				constants.STOCK_MOVEMENT_TYPE_OUT,
				purchase.ID,
				"Devolución de compra",
			); err != nil {
				return err
			}
		}

		return txPurchaseRepo.Delete(id)
	})
}
