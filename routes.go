package main

import (
	"libreria/app"
	"libreria/common"
	"libreria/controllers"
	"libreria/middlewares"
	"libreria/models"
	"libreria/repositories"
	"libreria/requests"
	"libreria/services"
	"net/http"

	peakauthgin "github.com/brunotarditi/peak-auth/sdk/go/gin"
	"github.com/gin-gonic/gin"
)

func SetupRoutes(r *gin.Engine, app *app.App) {

	// Common operations
	categoryOps := common.NewGormOperations[models.Category](app.DB)
	brandOps := common.NewGormOperations[models.Brand](app.DB)
	productOps := common.NewGormOperations[models.Product](app.DB)
	supplierOps := common.NewGormOperations[models.Supplier](app.DB)
	customerdOps := common.NewGormOperations[models.Customer](app.DB)
	// Repositorios
	dashboardRepo := repositories.NewDashboardRepository(app.DB)
	productRepo := repositories.NewProductRepository(app.DB)
	productStockRepo := repositories.NewProductStockRepository(app.DB)
	purchaseRepo := repositories.NewPurchaseRepository(app.DB)
	sellRepo := repositories.NewSellRepository(app.DB)
	priceListRepo := repositories.NewPriceListRepository(app.DB)
	stockMovementRepo := repositories.NewStockMovementRepository(app.DB)
	notificationRepo := repositories.NewNotificationRepository(app.DB)
	searchRepo := repositories.NewSearchRepository(app.DB)
	budgetRepo := repositories.NewBudgetRepository(app.DB)
	restockRepo := repositories.NewRestockRepository(app.DB)
	settingsRepo := repositories.NewSettingsRepository(app.DB)
	// Servicios
	notificationService := services.NewNotificationService(app.DB, notificationRepo)
	productService := services.NewProductService(app.DB, productRepo, categoryOps, brandOps)
	productStockService := services.NewProductStockServiceWithSettings(app.DB, productStockRepo, settingsRepo, notificationService)
	stockMovementService := services.NewStockMovementService(app.DB, stockMovementRepo)
	purchaseService := services.NewPurchaseService(app.DB, purchaseRepo, priceListRepo, productStockService, stockMovementService)
	sellService := services.NewSellService(app.DB, sellRepo, productStockRepo, priceListRepo, productStockService, stockMovementService)
	priceListService := services.NewPriceListService(app.DB, priceListRepo)
	dashboardService := services.NewDashboardService(app.DB, dashboardRepo, supplierOps, customerdOps, productOps)
	budgetService := services.NewBudgetServiceWithSettings(app.DB, budgetRepo, settingsRepo)
	settingsService := services.NewSettingsService(settingsRepo)
	searchService := services.NewSearchService(app.DB, searchRepo)
	restockService := services.NewRestockService(app.DB, restockRepo, purchaseService, settingsRepo)
	aiProvider := services.NewAzureOpenAIClientFromEnv()
	aiImportService := services.NewAIImportService(app.DB, aiProvider, settingsService, priceListService)

	// Controladores
	productController := controllers.NewProductController(productService)
	purchaseController := controllers.NewPurchaseController(purchaseService)
	sellController := controllers.NewSellController(sellService)
	priceListController := controllers.NewPriceListController(priceListService)
	dashboardController := controllers.NewDashboardController(dashboardService)
	budgetController := controllers.NewBudgetController(budgetService)
	authController := controllers.NewAuthController(app.PeakAuthClient, notificationService)
	notificationController := controllers.NewNotificationController(notificationService)
	searchController := controllers.NewSearchController(searchService)
	restockController := controllers.NewRestockController(restockService)
	settingsController := controllers.NewSettingsController(settingsService)
	aiImportController := controllers.NewAIImportController(aiImportService)

	router := r.Group("/api/v1")

	auth := router.Group("/auth")
	{
		auth.POST("/exchange", authController.ExchangeToken)
	}

	health := router.Group("/healthy")
	{
		health.GET("", func(ctx *gin.Context) {
			ctx.JSON(http.StatusOK, map[string]interface{}{"message": "success", "api": "libreria mariela", "status": "http.StatusOK", "description": "This is the REST API for the Libreria Mariela store"})
		})
	}

	private := router.Group("/")
	private.Use(peakauthgin.Middleware(app.PeakAuthClient))
	private.Use(middlewares.RoleMiddleware())
	private.Use(middlewares.AuditMiddleware(app.DB))

	{
		private.GET("/search", searchController.Search)

		categories := private.Group("/categories")
		{
			categories.GET("", common.Get(categoryOps))
			categories.GET("/export", common.Export(categoryOps, "categories"))
			categories.GET("/:id", common.GetByID(categoryOps))
			categories.POST("", common.Create[models.Category, requests.CategoryRequest](categoryOps))
			categories.POST("/list", common.CreateMany[models.Category, requests.CategoryRequestArray](categoryOps))
			categories.PUT("/:id", common.Update[models.Category, requests.CategoryRequest](categoryOps))
			categories.DELETE("/:id", common.Delete(categoryOps))
			categories.POST("/bulk-delete", common.BulkDelete(categoryOps))
		}
		brands := private.Group("/brands")
		{
			brands.GET("", common.Get(brandOps))
			brands.GET("/export", common.Export(brandOps, "brands"))
			brands.GET("/:id", common.GetByID(brandOps))
			brands.POST("", common.Create[models.Brand, requests.BrandRequest](brandOps))
			brands.POST("/list", common.CreateMany[models.Brand, requests.BrandRequestArray](brandOps))
			brands.PUT("/:id", common.Update[models.Brand, requests.BrandRequest](brandOps))
			brands.DELETE("/:id", common.Delete(brandOps))
			brands.POST("/bulk-delete", common.BulkDelete(brandOps))
		}
		customers := private.Group("/customers")
		{
			customers.GET("", common.Get(customerdOps))
			customers.GET("/export", common.Export(customerdOps, "customers"))
			customers.GET("/:id", common.GetByID(customerdOps))
			customers.POST("", common.Create[models.Customer, requests.CustomerRequest](customerdOps))
			customers.PUT("/:id", common.Update[models.Customer, requests.CustomerRequest](customerdOps))
			customers.DELETE("/:id", common.Delete(customerdOps))
			customers.POST("/bulk-delete", common.BulkDelete(customerdOps))
		}
		suppliers := private.Group("/suppliers")
		{
			suppliers.GET("", common.Get(supplierOps))
			suppliers.GET("/export", common.Export(supplierOps, "suppliers"))
			suppliers.GET("/:id", common.GetByID(supplierOps))
			suppliers.POST("", common.Create[models.Supplier, requests.SupplierRequest](supplierOps))
			suppliers.PUT("/:id", common.Update[models.Supplier, requests.SupplierRequest](supplierOps))
			suppliers.DELETE("/:id", common.Delete(supplierOps))
			suppliers.POST("/bulk-delete", common.BulkDelete(supplierOps))
		}
		products := private.Group("/products")
		{
			products.POST("/ai-parse", aiImportController.Parse)
			products.POST("/ai-commit", aiImportController.Commit)
			products.GET("/:id", common.GetByID(productOps))
			products.GET("", productController.FindAllWithCategoriesAndBrands())
			products.GET("/export", productController.GetExport())
			products.POST("", common.Create[models.Product, requests.ProductRequest](productOps))
			products.POST("/import", productController.ImportFromExcel())
			products.PUT("/:id", common.Update[models.Product, requests.ProductRequest](productOps))
			products.DELETE("/:id", common.Delete(productOps))
			products.POST("/bulk-delete", common.BulkDelete(productOps))
		}
		purchases := private.Group("/purchases")
		{
			ops := common.NewGormOperations[models.Purchase](app.DB.Preload("Supplier").Preload("Items").Preload("Items.Product"))
			purchases.GET("", common.Get(ops))
			purchases.GET("/:id", common.GetByID(ops))
			purchases.POST("", purchaseController.CreatePurchase())
			purchases.DELETE("/:id", purchaseController.DeletePurchase())
		}
		sells := private.Group("/sells")
		{
			ops := common.NewGormOperations[models.Sell](app.DB.Preload("Customer").Preload("Items").Preload("Items.Product"))
			sells.GET("", common.Get(ops))
			sells.GET("/:id", common.GetByID(ops))
			sells.POST("", sellController.CreateSell())
			sells.DELETE("/:id", sellController.DeleteSell())
		}
		productStocks := private.Group("/product-stocks")
		{
			ops := common.NewGormOperations[models.ProductStock](app.DB.Preload("Product"))
			productStocks.GET("", common.Get(ops))
			productStocks.GET("/:id", common.GetByID(ops))
		}
		stocks := private.Group("/stocks")
		{
			ops := common.NewGormOperations[models.StockMovement](app.DB)
			stocks.GET("", common.Get(ops))
			stocks.GET("/:id", common.GetByID(ops))
		}
		priceLists := private.Group("/prices")
		{
			ops := common.NewGormOperations[models.PriceList](app.DB.Preload("Product"))
			priceLists.GET("", common.Get(ops))
			priceLists.GET("/current", priceListController.GetAllCurrent())
			priceLists.GET("/product/:product_id", priceListController.GetCurrentByProductID())
			priceLists.GET("/:id", common.GetByID(ops))
			priceLists.POST("", priceListController.SetPrice())
		}
		dashboard := private.Group("/dashboard")
		{
			dashboard.GET("", dashboardController.GetData())
		}

		budgets := private.Group("/budgets")
		{
			budgets.GET("", budgetController.GetAll)
			budgets.GET("/:id", budgetController.GetByID)
			budgets.POST("", budgetController.Create)
			budgets.DELETE("/:id", budgetController.Delete)
			budgets.GET("/:id/pdf", budgetController.GetBudgetPDF)
			budgets.GET("/:id/export", budgetController.GetBudgetPDF)
		}

		restockLists := private.Group("/restock-lists")
		{
			restockLists.GET("", restockController.GetAll)
			restockLists.GET("/low-stock", restockController.GetLowStock)
			restockLists.GET("/:id", restockController.GetByID)
			restockLists.POST("", restockController.Create)
			restockLists.PUT("/:id", restockController.Update)
			restockLists.PATCH("/:id/items/:item_id/toggle", restockController.ToggleItem)
			restockLists.POST("/:id/convert-to-purchase", restockController.ConvertToPurchase)
			restockLists.DELETE("/:id", restockController.Delete)
		}

		settings := private.Group("/settings")
		{
			settings.GET("", settingsController.Get)
			settings.PUT("", settingsController.Update)
		}

		notifications := private.Group("/notifications")
		{
			notifications.GET("", notificationController.GetNotifications)
			notifications.PATCH("/:id/read", notificationController.MarkAsRead)
			notifications.PATCH("/read-all", notificationController.MarkAllAsRead)
			notifications.DELETE("/:id", notificationController.Delete)
			notifications.DELETE("", notificationController.ClearAll)
		}

	}
}
