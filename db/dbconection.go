package db

import (
	"fmt"
	"libreria/models"
	"log"
	"os"
	"strings"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var postgresqlDB *gorm.DB

func ConnectDB() (db *gorm.DB) {

	// Validar variables de entorno
	requiredEnvVars := []string{"DB_USER", "DB_PASSWORD", "DB_HOST", "DB_PORT", "DB_NAME"}
	for _, envVar := range requiredEnvVars {
		if os.Getenv(envVar) == "" {
			log.Fatalf("Error: la variable de entorno %s no está definida", envVar)
		}
	}

	sslMode := strings.ToLower(os.Getenv("DB_SSLMODE"))
	if strings.EqualFold(os.Getenv("ENV"), "production") {
		switch sslMode {
		case "require", "verify-ca", "verify-full":
		default:
			log.Fatal("Error: en producción DB_SSLMODE debe ser require, verify-ca o verify-full")
		}
	} else if sslMode == "" {
		sslMode = "disable"
	}

	dsn := fmt.Sprintf(
		"host=%s user=%s password=%s dbname=%s port=%s sslmode=%s TimeZone=America/Argentina/Buenos_Aires",
		os.Getenv("DB_HOST"),
		os.Getenv("DB_USER"),
		os.Getenv("DB_PASSWORD"),
		os.Getenv("DB_NAME"),
		os.Getenv("DB_PORT"),
		sslMode,
	)
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})

	if err != nil {
		log.Fatal("Error conectando a la base de datos:", err)
	}

	postgresqlDB = db
	return postgresqlDB
}

func AutoMigrate() {
	if postgresqlDB == nil {
		log.Fatal("La base de datos no está inicializada")
	}
	if err := postgresqlDB.AutoMigrate(
		&models.Category{},
		&models.Brand{},
		&models.Customer{},
		&models.Supplier{},
		&models.Product{},
		&models.Purchase{},
		&models.PurchaseItem{},
		&models.Sell{},
		&models.SellItem{},
		&models.PriceList{},
		&models.ProductStock{},
		&models.StockMovement{},
		&models.AuditLog{},
		&models.Notification{},
		&models.NotificationUserState{},
		&models.Budget{},
		&models.RestockList{},
		&models.RestockItem{},
		&models.StoreSettings{},
	); err != nil {
		log.Fatalf("Error ejecutando AutoMigrate: %v", err)
	}
}

func DisconnectDB() {
	if postgresqlDB == nil {
		log.Fatal("La base de datos no está inicializada")
	}
	connect, err := postgresqlDB.DB()
	if err != nil {
		log.Fatal("Error al obtener la conexión de la base de datos:", err)
	}
	if err := connect.Close(); err != nil {
		log.Fatal("Error al cerrar la conexión:", err)
	}
}

func GetDatabaseMySQL() *gorm.DB {
	if postgresqlDB == nil {
		log.Fatal("La base de datos no está inicializada")
	}
	return postgresqlDB
}
