package controllers

import (
	"libreria/requests"
	"libreria/services"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type SellController struct {
	service services.SellService
}

func NewSellController(service services.SellService) *SellController {
	return &SellController{service: service}
}

func (c *SellController) CreateSell() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		var request requests.SellRequest
		if err := ctx.ShouldBindJSON(&request); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		sell, err := c.service.CreateSell(request)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		ctx.JSON(http.StatusCreated, sell)
	}
}

func (c *SellController) DeleteSell() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		id := ctx.Param("id")
		sellID, err := strconv.ParseUint(id, 10, 64)
		if err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido: debe ser numérico"})
			return
		}
		if err := c.service.DeleteSell(sellID); err != nil {
			ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		ctx.JSON(204, nil)
	}
}
