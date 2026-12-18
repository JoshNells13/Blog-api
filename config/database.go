package config

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"

	"blog-api/models"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var DB *gorm.DB

func LoadEnv() {
	_ = godotenv.Load()
}

func ConnectDatabase() {
	LoadEnv()

	dsn := os.Getenv("DATABASE_URL")
	dbname := getEnv("DB_NAME", "blog_management_db")
	if dsn == "" {
		host := getEnv("DB_HOST", "127.0.0.1")
		port := getEnv("DB_PORT", "3306")
		user := getEnv("DB_USER", "root")
		password := os.Getenv("DB_PASSWORD")
		charset := getEnv("DB_CHARSET", "utf8mb4")

		dsn = fmt.Sprintf(
			"%s:%s@tcp(%s:%s)/%s?charset=%s&parseTime=True&loc=Local",
			user, password, host, port, dbname, charset,
		)
	}

	database, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Failed to connect to MySQL database '%s': %v", dbname, err)
	}

	if err := MigrateDatabase(database); err != nil {
		log.Fatalf("Failed to migrate database: %v", err)
	}

	DB = database

	if err := SeedAdminUser(database); err != nil {
		log.Printf("Warning: failed to seed admin user: %v", err)
	}

	log.Println("MySQL database connection established and migrated successfully")
}

func MigrateDatabase(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.User{},
		&models.Category{},
		&models.Post{},
	)
}

func SeedAdminUser(db *gorm.DB) error {
	adminEmail := strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL")))
	adminPassword := os.Getenv("ADMIN_PASSWORD")
	if adminEmail == "" || adminPassword == "" {
		return nil
	}

	var existing models.User
	err := db.Where("LOWER(email) = ?", adminEmail).First(&existing).Error
	if err == nil {
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}

	hashed, err := bcrypt.GenerateFromPassword([]byte(adminPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	adminName := strings.TrimSpace(getEnv("ADMIN_NAME", "Administrator"))
	admin := models.User{
		Name:     adminName,
		Email:    adminEmail,
		Password: string(hashed),
		Role:     models.RoleAdmin,
	}

	return db.Create(&admin).Error
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
