package services

import (
	"errors"
	"fmt"
	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
	"libreria/utils"
	"time"

	"gorm.io/gorm"
)

type PriceListService interface {
	SetPrice(request requests.PriceListRequest) (models.PriceList, error)
	GetCurrentByProductID(productID uint) (models.PriceList, error)
	GetAllCurrent() ([]models.PriceList, error)
}

type TransactionalPriceListService interface {
	SetPriceInTransaction(tx *gorm.DB, productID uint, cost, price float64, effectiveAt time.Time) (models.PriceList, error)
}

type priceListService struct {
	db            *gorm.DB
	priceListRepo repositories.PriceListRepository
}

func NewPriceListService(db *gorm.DB, priceListRepo repositories.PriceListRepository) PriceListService {
	return &priceListService{
		db:            db,
		priceListRepo: priceListRepo,
	}
}

func (s *priceListService) SetPrice(request requests.PriceListRequest) (models.PriceList, error) {
	if err := request.Validate(s.db); err != nil {
		return models.PriceList{}, err
	}

	var created models.PriceList
	err := s.db.Transaction(func(tx *gorm.DB) error {
		txPriceListRepo := s.priceListRepo.WithTx(tx)

		var product models.Product
		if err := tx.First(&product, request.ProductID).Error; err != nil {
			return fmt.Errorf("producto con ID %d no encontrado", request.ProductID)
		}

		now := time.Now()
		var cost float64
		if request.Cost != nil {
			cost = *request.Cost
		} else {
			// Si solo cambia el precio de venta manualmente, conservamos el último costo de referencia si existe
			prev, err := txPriceListRepo.FindCurrentByProductID(request.ProductID, now)
			if err == nil {
				cost = prev.Cost
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
		}

		var salePrice float64
		if request.Price != nil {
			salePrice = *request.Price
		} else {
			salePrice = utils.CalculateSuggestedSalePrice(cost, product.ProfitMargin)
		}

		if err := txPriceListRepo.DeactivateByProductID(request.ProductID); err != nil {
			return err
		}

		created = models.PriceList{
			ProductID:   request.ProductID,
			Cost:        cost,
			Price:       salePrice,
			EffectiveAt: now,
			IsActive:    true,
		}
		if err := txPriceListRepo.Create(&created); err != nil {
			return err
		}

		created.Product = product
		return nil
	})

	if err != nil {
		return models.PriceList{}, err
	}

	return created, nil
}

func (s *priceListService) SetPriceInTransaction(tx *gorm.DB, productID uint, cost, price float64, effectiveAt time.Time) (models.PriceList, error) {
	txRepo := s.priceListRepo.WithTx(tx)
	if err := txRepo.DeactivateByProductID(productID); err != nil {
		return models.PriceList{}, err
	}
	created := models.PriceList{
		ProductID:   productID,
		Cost:        cost,
		Price:       price,
		EffectiveAt: effectiveAt,
		IsActive:    true,
	}
	if err := txRepo.Create(&created); err != nil {
		return models.PriceList{}, err
	}
	return created, nil
}

func (s *priceListService) GetCurrentByProductID(productID uint) (models.PriceList, error) {
	return s.priceListRepo.FindCurrentByProductID(productID, time.Now())
}

func (s *priceListService) GetAllCurrent() ([]models.PriceList, error) {
	return s.priceListRepo.FindAllCurrent(time.Now())
}
