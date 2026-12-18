package services

import (
	"errors"
	"fmt"
	"libreria/constants"
	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
	"math"
	"time"

	"gorm.io/gorm"
)

type SellService interface {
	CreateSell(request requests.SellRequest) (models.Sell, error)
	DeleteSell(id uint64) error
}

type sellService struct {
	db                   *gorm.DB
	sellRepo             repositories.SellRepository
	productStockRepo     repositories.ProductStockRepository
	priceListRepo        repositories.PriceListRepository
	productStockService  ProductStockService
	stockMovementService StockMovementService
}

func NewSellService(db *gorm.DB, sellRepo repositories.SellRepository, productStockRepo repositories.ProductStockRepository, priceListRepo repositories.PriceListRepository, productStockService ProductStockService, stockMovementService StockMovementService) SellService {
	return &sellService{
		db:                   db,
		sellRepo:             sellRepo,
		productStockRepo:     productStockRepo,
		priceListRepo:        priceListRepo,
		productStockService:  productStockService,
		stockMovementService: stockMovementService,
	}
}

func (s *sellService) CreateSell(request requests.SellRequest) (models.Sell, error) {
	if err := request.Validate(s.db); err != nil {
		return models.Sell{}, err
	}

	model, err := request.ToModel()
	if err != nil {
		return models.Sell{}, err
	}

	overridePriceByProduct := make(map[uint]*float64, len(request.Items))
	for _, reqItem := range request.Items {
		overridePriceByProduct[reqItem.ProductID] = reqItem.Price
	}

	var sell models.Sell
	err = s.db.Transaction(func(tx *gorm.DB) error {
		txSellRepo := s.sellRepo.WithTx(tx)
		txProductStockRepo := s.productStockRepo.WithTx(tx)
		txPriceListRepo := s.priceListRepo.WithTx(tx)
		txProductStockService := s.productStockService.WithTx(tx)
		txStockMovementService := s.stockMovementService.WithTx(tx)

		sell = model
		var total float64
		now := time.Now()

		// 1. Validar stock y asignar precios (manual si vino en el request, o vigente de lista)
		for i := range sell.Items {
			item := &sell.Items[i]

			productStock, err := txProductStockRepo.FindByID(item.ProductID)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("el producto %d no tiene registro de stock", item.ProductID)
				}
				return err
			}

			if productStock.Quantity < item.Quantity {
				return fmt.Errorf("stock insuficiente para producto %d (disponible: %d, solicitado: %d)", item.ProductID, productStock.Quantity, item.Quantity)
			}

			priceList, err := txPriceListRepo.FindCurrentByProductID(item.ProductID, now)
			if overridePrice := overridePriceByProduct[item.ProductID]; overridePrice != nil {
				item.Price = *overridePrice
				if err == nil {
					item.UnitCost = priceList.Cost
				} else if errors.Is(err, gorm.ErrRecordNotFound) {
					item.UnitCost = 0
				} else {
					return err
				}
			} else {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("no hay un precio de lista activo y vigente para el producto %d", item.ProductID)
				}
				if err != nil {
					return err
				}
				item.Price = priceList.Price
				item.UnitCost = priceList.Cost
			}

			total += item.Price * float64(item.Quantity)
		}

		sell.Total = math.Round(total*100) / 100

		// 2. Guardar la cabecera (Sell) y sus ítems (SellItem) en cascada para obtener sell.ID
		if err := txSellRepo.Create(&sell); err != nil {
			return err
		}

		// 3. Descontar stock y registrar cada movimiento vinculado a sell.ID
		for _, item := range sell.Items {
			if err := applyMovementFlow(
				txProductStockService,
				txStockMovementService,
				item.ProductID,
				item.Quantity,
				constants.STOCK_MOVEMENT_TYPE_OUT,
				sell.ID,
				"Nueva venta",
			); err != nil {
				return err
			}
		}

		return nil
	})

	if err != nil {
		return models.Sell{}, err
	}

	return sell, nil
}

func (s *sellService) DeleteSell(id uint64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		txSellRepo := s.sellRepo.WithTx(tx)
		txProductStockService := s.productStockService.WithTx(tx)
		txStockMovementService := s.stockMovementService.WithTx(tx)

		sell, err := txSellRepo.FindByID(id)
		if err != nil {
			return err
		}

		for _, item := range sell.Items {
			if err := applyMovementFlow(
				txProductStockService,
				txStockMovementService,
				item.ProductID,
				item.Quantity,
				constants.STOCK_MOVEMENT_TYPE_IN,
				sell.ID,
				"Devolución de venta",
			); err != nil {
				return err
			}
		}

		return txSellRepo.Delete(id)
	})
}
