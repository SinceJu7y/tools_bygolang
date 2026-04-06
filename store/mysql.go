package store

import (
	"database/sql"
	"fmt"
	"os"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

var db *gorm.DB

// InitMySQL 初始化 GORM 连接并执行自动迁移。
func InitMySQL() error {
	config := loadMySQLConfig()

	bootstrapDSN := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/?charset=utf8mb4&parseTime=true&loc=Local",
		config.User,
		config.Password,
		config.Host,
		config.Port,
	)

	bootstrapDB, err := sql.Open("mysql", bootstrapDSN)
	if err != nil {
		return fmt.Errorf("打开 MySQL 引导连接失败: %w", err)
	}
	defer bootstrapDB.Close()

	if err := bootstrapDB.Ping(); err != nil {
		return fmt.Errorf("连接 MySQL 失败: %w", err)
	}

	if _, err := bootstrapDB.Exec(fmt.Sprintf(
		"CREATE DATABASE IF NOT EXISTS `%s` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci",
		config.Database,
	)); err != nil {
		return fmt.Errorf("创建数据库失败: %w", err)
	}

	appDSN := fmt.Sprintf(
		"%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true&loc=Local",
		config.User,
		config.Password,
		config.Host,
		config.Port,
		config.Database,
	)

	gormDB, err := gorm.Open(mysql.Open(appDSN), &gorm.Config{})
	if err != nil {
		return fmt.Errorf("打开 GORM 数据库连接失败: %w", err)
	}

	sqlDB, err := gormDB.DB()
	if err != nil {
		return fmt.Errorf("获取底层数据库连接失败: %w", err)
	}

	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	if err := sqlDB.Ping(); err != nil {
		return fmt.Errorf("连接业务数据库失败: %w", err)
	}

	db = gormDB

	if err := db.AutoMigrate(&VideoTaskRecord{}); err != nil {
		return fmt.Errorf("自动迁移 video_tasks 表失败: %w", err)
	}

	return nil
}

// DB 返回全局 GORM 连接。
func DB() *gorm.DB {
	return db
}

type mysqlConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
}

func loadMySQLConfig() mysqlConfig {
	return mysqlConfig{
		Host:     getenv("MYSQL_HOST", "127.0.0.1"),
		Port:     getenv("MYSQL_PORT", "3306"),
		User:     getenv("MYSQL_USER", "root"),
		Password: getenv("MYSQL_PASSWORD", "123456"),
		Database: getenv("MYSQL_DATABASE", "tools_bygolang"),
	}
}

func getenv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
