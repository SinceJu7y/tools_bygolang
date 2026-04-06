package service

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/SinceJu7y/tools_bygolang/store"
)

const (
	defaultRetentionHours = 24
	defaultCleanupMinutes = 60
)

// StartStorageCleaner 定时清理过期文件。
func StartStorageCleaner() {
	retention := time.Duration(loadIntEnv("STORAGE_RETENTION_HOURS", defaultRetentionHours)) * time.Hour
	interval := time.Duration(loadIntEnv("STORAGE_CLEANUP_INTERVAL_MINUTES", defaultCleanupMinutes)) * time.Minute

	// 启动时先跑一次，避免历史文件一直堆着。
	go func() {
		runStorageCleanup(retention)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for range ticker.C {
			runStorageCleanup(retention)
		}
	}()
}

func runStorageCleanup(retention time.Duration) {
	root := "storage"
	expireBefore := time.Now().Add(-retention)
	deletedCount := 0

	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			return nil
		}
		if info.ModTime().After(expireBefore) {
			return nil
		}

		if removeErr := os.Remove(path); removeErr == nil {
			deletedCount++
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = store.MarkVideoTaskFileDeleted(ctx, path, time.Now(), "结果文件已过期清理，下载链接失效")
			cancel()
		}
		return nil
	})

	if deletedCount > 0 {
		log.Printf("storage cleanup removed %d expired files", deletedCount)
	}
}

func loadIntEnv(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
