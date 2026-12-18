package controllers

import (
	"libreria/requests"
	"libreria/services"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type PurchaseController struct {
	service services.PurchaseService
}

func NewPurchaseController(service services.PurchaseService) *PurchaseController {
	return &PurchaseController{service: service}
}

func (c *PurchaseController) CreatePurchase() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var request requests.PurchaseRequest
		if err := ctx.ShouldBindJSON(&request); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		purchase, err := c.service.CreatePurchase(request)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusCreated, purchase)
	}
}

func (c *PurchaseController) DeletePurchase() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		id := ctx.Param("id")
		purchaseID, err := strconv.ParseUint(id, 10, 64)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido: debe ser numérico"})
			return
		}
		if err := c.service.DeletePurchase(purchaseID); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(204, nil)
	}
}
