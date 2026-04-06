package service

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/SinceJu7y/tools_bygolang/store"
)

// ListAllTasks 返回任务中心需要的最近任务。
func ListAllTasks(limit int) ([]store.VideoTaskView, error) {
	return ListVideoTasks(limit)
}

// CleanupGenericTaskFiles 从任务中心清理已结束任务的文件。
func CleanupGenericTaskFiles(taskID string) (store.VideoTaskView, error) {
	return CleanupVideoTaskFiles(taskID)
}

func createCompletedToolTaskRecord(toolType, taskID, originalName, targetFormat, inputPath, outputPath, strategy string, outputSizeMB float64, latestMessage string) error {
	now := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	record := store.VideoTaskRecord{
		TaskID:         taskID,
		ToolType:       toolType,
		OriginalName:   originalName,
		TargetFormat:   targetFormat,
		Status:         "succeeded",
		Progress:       100,
		InputPath:      inputPath,
		OutputPath:     outputPath,
		FFmpegStrategy: strategy,
		OutputSizeMB:   outputSizeMB,
		ErrorMessage:   nil,
		LatestMessage:  stringPtr(latestMessage),
		FileDeleted:    false,
		FileDeletedAt:  nil,
		CreatedAt:      now,
		StartedAt:      &now,
		FinishedAt:     &now,
		UpdatedAt:      now,
	}

	return store.InsertVideoTask(ctx, record)
}

func taskIDForTool(prefix string, sequence uint64) string {
	return fmt.Sprintf("%s_%s_%d", prefix, time.Now().Format("20060102150405"), sequence)
}

func buildTaskDownloadURL(toolType, outputPath string) string {
	if outputPath == "" {
		return ""
	}
	base := filepath.Base(outputPath)
	switch toolType {
	case "video":
		return "/downloads/videos/" + base
	case "image":
		return "/downloads/images/" + base
	case "pdf":
		return "/downloads/pdfs/" + base
	default:
		return ""
	}
}
