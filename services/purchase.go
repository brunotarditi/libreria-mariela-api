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

type purchaseService struct {
	db                   *gorm.DB
	purchaseRepo         repositories.PurchaseRepository
	priceListRepo        repositories.PriceListRepository
	productStockService  ProductStockService
	stockMovementService StockMovementService
}

func NewPurchaseService(db *gorm.DB, purchaseRepo repositories.PurchaseRepository, priceListRepo repositories.PriceListRepository, productStockService ProductStockService, stockMovementService StockMovementService) PurchaseService {
	return &purchaseService{
		db:                   db,
		purchaseRepo:         purchaseRepo,
		priceListRepo:        priceListRepo,
		productStockService:  productStockService,
		stockMovementService: stockMovementService,
	}
}

func (s *purchaseService) CreatePurchase(request requests.PurchaseRequest) (models.Purchase, error) {
	if err := request.Validate(s.db); err != nil {
		return models.Purchase{}, err
	}

	purchase, err := request.ToModel()
	if err != nil {
		return models.Purchase{}, err
	}

	salePriceByProduct := make(map[uint]*float64, len(request.Items))
	for _, reqItem := range request.Items {
		salePriceByProduct[reqItem.ProductID] = reqItem.SalePrice
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		txPurchaseRepo := s.purchaseRepo.WithTx(tx)
		txPriceListRepo := s.priceListRepo.WithTx(tx)
		txProductStockService := s.productStockService.WithTx(tx)
		txStockMovementService := s.stockMovementService.WithTx(tx)

		// 1. Traer todos los productos de la compra en 1 sola consulta para obtener su ProfitMargin
		productIDs := make([]uint, 0, len(purchase.Items))
		for _, item := range purchase.Items {
			productIDs = append(productIDs, item.ProductID)
		}

		var products []models.Product
		if err := tx.Where("id IN ?", productIDs).Find(&products).Error; err != nil {
			return err
		}

		marginByProduct := make(map[uint]float64, len(products))
		for _, p := range products {
			marginByProduct[p.ID] = p.ProfitMargin
		}

		// 2. Calcular SuggestedPrice para cada ítem (para devolverlo al front)
		for i := range purchase.Items {
			item := &purchase.Items[i]
			margin, ok := marginByProduct[item.ProductID]
			if !ok {
				return fmt.Errorf("producto con ID %d no encontrado", item.ProductID)
			}
			item.SuggestedPrice = utils.CalculateSuggestedSalePrice(item.Cost, margin)
		}

		// 3. Crear cabecera + ítems en cascada (genera purchase.ID)
		if err := txPurchaseRepo.Create(&purchase); err != nil {
			return err
		}

		now := time.Now()

		// 4. Sumar stock, registrar movimientos y actualizar/inicializar precio vigente si corresponde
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
				return err
			}

			if customSalePrice := salePriceByProduct[item.ProductID]; customSalePrice != nil {
				// El usuario definió manualmente el precio final al cargar la compra
				if err := txPriceListRepo.DeactivateByProductID(item.ProductID); err != nil {
					return err
				}
				newPrice := models.PriceList{
					ProductID:   item.ProductID,
					Cost:        item.Cost,
					Price:       *customSalePrice,
					EffectiveAt: now,
					IsActive:    true,
				}
				if err := txPriceListRepo.Create(&newPrice); err != nil {
					return err
				}
			} else {
				// Si el producto todavía no tiene ningún precio vigente, inicializamos con el sugerido
				// Si ya tiene precio manual vigente, lo respetamos intacto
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
						return err
					}
				} else if err != nil {
					return err
				}
			}
		}

		return nil
	})

	if err != nil {
		return models.Purchase{}, err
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
