package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// VideoTaskRecord 对应任务表。
type VideoTaskRecord struct {
	TaskID         string     `json:"task_id" gorm:"column:task_id;type:varchar(64);primaryKey"`
	ToolType       string     `json:"tool_type" gorm:"column:tool_type;type:varchar(32);not null;default:video;index"`
	OriginalName   string     `json:"original_name" gorm:"column:original_name;type:varchar(255);not null"`
	TargetFormat   string     `json:"target_format" gorm:"column:target_format;type:varchar(32);not null"`
	Status         string     `json:"status" gorm:"column:status;type:varchar(32);not null;index"`
	Progress       int        `json:"progress" gorm:"column:progress;not null;default:0"`
	InputPath      string     `json:"-" gorm:"column:input_path;type:varchar(500);not null"`
	OutputPath     string     `json:"output_path" gorm:"column:output_path;type:varchar(500);not null"`
	FFmpegStrategy string     `json:"ffmpeg_strategy" gorm:"column:ffmpeg_strategy;type:varchar(128);not null;default:''"`
	OutputSizeMB   float64    `json:"output_size_mb" gorm:"column:output_size_mb;type:decimal(10,2);not null;default:0"`
	ErrorMessage   *string    `json:"-" gorm:"column:error_message;type:text"`
	LatestMessage  *string    `json:"-" gorm:"column:latest_message;type:text"`
	FileDeleted    bool       `json:"file_deleted" gorm:"column:file_deleted;not null;default:false"`
	FileDeletedAt  *time.Time `json:"-" gorm:"column:file_deleted_at"`
	CreatedAt      time.Time  `json:"created_at" gorm:"column:created_at;not null;index"`
	StartedAt      *time.Time `json:"-" gorm:"column:started_at"`
	FinishedAt     *time.Time `json:"-" gorm:"column:finished_at"`
	UpdatedAt      time.Time  `json:"updated_at" gorm:"column:updated_at;not null"`
}

func (VideoTaskRecord) TableName() string {
	return "video_tasks"
}

// VideoTaskView 是返回给前端的任务结构。
type VideoTaskView struct {
	TaskID         string  `json:"task_id"`
	ToolType       string  `json:"tool_type"`
	OriginalName   string  `json:"original_name"`
	TargetFormat   string  `json:"target_format"`
	Status         string  `json:"status"`
	Progress       int     `json:"progress"`
	DownloadURL    string  `json:"download_url"`
	OutputName     string  `json:"output_name"`
	FFmpegStrategy string  `json:"ffmpeg_strategy"`
	OutputSizeMB   float64 `json:"output_size_mb"`
	ErrorMessage   string  `json:"error_message"`
	LatestMessage  string  `json:"latest_message"`
	FileDeleted    bool    `json:"file_deleted"`
	FileDeletedAt  string  `json:"file_deleted_at"`
	CreatedAt      string  `json:"created_at"`
	StartedAt      string  `json:"started_at"`
	FinishedAt     string  `json:"finished_at"`
}

func InsertVideoTask(ctx context.Context, record VideoTaskRecord) error {
	if err := DB().WithContext(ctx).Create(&record).Error; err != nil {
		return fmt.Errorf("创建任务记录失败: %w", err)
	}
	return nil
}

func MarkVideoTaskFileDeleted(ctx context.Context, filePath string, deletedAt time.Time, latestMessage string) error {
	updates := map[string]any{
		"file_deleted":    true,
		"file_deleted_at": deletedAt,
		"latest_message":  latestMessage,
		"updated_at":      time.Now(),
	}

	if err := DB().
		WithContext(ctx).
		Model(&VideoTaskRecord{}).
		Where("output_path = ? OR input_path = ?", filePath, filePath).
		Updates(updates).Error; err != nil {
		return fmt.Errorf("更新任务文件清理状态失败: %w", err)
	}
	return nil
}

func MarkVideoTaskDeletedByID(ctx context.Context, taskID string, deletedAt time.Time, latestMessage string) error {
	updates := map[string]any{
		"file_deleted":    true,
		"file_deleted_at": deletedAt,
		"latest_message":  latestMessage,
		"updated_at":      time.Now(),
	}

	if err := DB().
		WithContext(ctx).
		Model(&VideoTaskRecord{}).
		Where("task_id = ?", taskID).
		Updates(updates).Error; err != nil {
		return fmt.Errorf("按任务 ID 更新文件清理状态失败: %w", err)
	}
	return nil
}

func UpdateVideoTaskRunning(ctx context.Context, taskID, latestMessage string, startedAt time.Time) error {
	updates := map[string]any{
		"status":         "running",
		"latest_message": latestMessage,
		"started_at":     startedAt,
		"updated_at":     time.Now(),
	}
	if err := DB().WithContext(ctx).Model(&VideoTaskRecord{}).Where("task_id = ?", taskID).Updates(updates).Error; err != nil {
		return fmt.Errorf("更新任务运行状态失败: %w", err)
	}
	return nil
}

func UpdateVideoTaskProgress(ctx context.Context, taskID string, progress int, latestMessage string) error {
	updates := map[string]any{
		"progress":       progress,
		"latest_message": latestMessage,
		"updated_at":     time.Now(),
	}
	if err := DB().WithContext(ctx).Model(&VideoTaskRecord{}).Where("task_id = ?", taskID).Updates(updates).Error; err != nil {
		return fmt.Errorf("更新任务进度失败: %w", err)
	}
	return nil
}

func UpdateVideoTaskSuccess(ctx context.Context, taskID, strategy, latestMessage string, outputSizeMB float64, finishedAt time.Time) error {
	updates := map[string]any{
		"status":          "succeeded",
		"progress":        100,
		"ffmpeg_strategy": strategy,
		"output_size_mb":  outputSizeMB,
		"latest_message":  latestMessage,
		"finished_at":     finishedAt,
		"updated_at":      time.Now(),
	}
	if err := DB().WithContext(ctx).Model(&VideoTaskRecord{}).Where("task_id = ?", taskID).Updates(updates).Error; err != nil {
		return fmt.Errorf("更新任务成功状态失败: %w", err)
	}
	return nil
}

func UpdateVideoTaskFailed(ctx context.Context, taskID, errorMessage, latestMessage string, finishedAt time.Time) error {
	updates := map[string]any{
		"status":         "failed",
		"error_message":  errorMessage,
		"latest_message": latestMessage,
		"finished_at":    finishedAt,
		"updated_at":     time.Now(),
	}
	if err := DB().WithContext(ctx).Model(&VideoTaskRecord{}).Where("task_id = ?", taskID).Updates(updates).Error; err != nil {
		return fmt.Errorf("更新任务失败状态失败: %w", err)
	}
	return nil
}

func GetVideoTaskByID(ctx context.Context, taskID string) (VideoTaskRecord, error) {
	var record VideoTaskRecord
	err := DB().WithContext(ctx).Where("task_id = ?", taskID).First(&record).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return VideoTaskRecord{}, fmt.Errorf("任务不存在")
		}
		return VideoTaskRecord{}, fmt.Errorf("查询任务失败: %w", err)
	}
	return record, nil
}

func ListRecentVideoTasks(ctx context.Context, limit int) ([]VideoTaskRecord, error) {
	var records []VideoTaskRecord
	err := DB().
		WithContext(ctx).
		Order("created_at DESC").
		Limit(limit).
		Find(&records).Error
	if err != nil {
		return nil, fmt.Errorf("查询任务列表失败: %w", err)
	}
	return records, nil
}
