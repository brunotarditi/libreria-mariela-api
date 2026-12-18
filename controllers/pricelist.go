package controllers

import (
	"errors"
	"libreria/requests"
	"libreria/services"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PriceListController struct {
	service services.PriceListService
}

func NewPriceListController(service services.PriceListService) *PriceListController {
	return &PriceListController{service: service}
}

func (c *PriceListController) SetPrice() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var request requests.PriceListRequest
		if err := ctx.ShouldBindJSON(&request); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		priceList, err := c.service.SetPrice(request)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusCreated, priceList)
	}
}

func (c *PriceListController) GetCurrentByProductID() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		id := ctx.Param("product_id")
		productID, err := strconv.ParseUint(id, 10, 64)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID de producto inválido: debe ser numérico"})
			return
		}

		priceList, err := c.service.GetCurrentByProductID(uint(productID))
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				ctx.JSON(http.StatusNotFound, gin.H{"error": "El producto no tiene un precio vigente cargado"})
				return
			}
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusOK, priceList)
	}
}

func (c *PriceListController) GetAllCurrent() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		prices, err := c.service.GetAllCurrent()
		if err != nil {
			ctx.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusOK, prices)
	}
}
