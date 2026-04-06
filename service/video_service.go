package service

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SinceJu7y/tools_bygolang/store"
)

const (
	uploadDir = "storage/uploads"
	outputDir = "storage/outputs"
)

var (
	// 视频转码比较吃资源，这里维持单并发。
	transcodeSemaphore = make(chan struct{}, 1)
	jobSequence        uint64
)

// VideoJob 描述一次视频任务。
type VideoJob struct {
	TaskID          string
	InputPath       string
	OutputPath      string
	TargetFormat    string
	OriginalName    string
	OriginalExt     string
	SafeBaseName    string
	FFmpegArguments []string
}

// VideoResult 保存输出文件信息。
type VideoResult struct {
	OutputPath   string
	OutputSizeMB float64
	StrategyName string
}

// SupportedFormats 返回可选目标格式。
func SupportedFormats() []string {
	return []string{"mp4", "mov", "mkv", "avi", "webm"}
}

// PrepareUpload 生成任务所需的基础信息。
func PrepareUpload(fileHeader *multipart.FileHeader, targetFormat string) (VideoJob, error) {
	targetFormat = strings.ToLower(strings.TrimSpace(targetFormat))
	if !isSupportedFormat(targetFormat) {
		return VideoJob{}, errors.New("暂不支持该目标格式")
	}

	if err := ensureDirectories(); err != nil {
		return VideoJob{}, err
	}

	originalExt := strings.ToLower(filepath.Ext(fileHeader.Filename))
	baseName := strings.TrimSuffix(fileHeader.Filename, originalExt)
	safeBaseName := sanitizeFilename(baseName)
	if safeBaseName == "" {
		safeBaseName = "video"
	}

	jobID := atomic.AddUint64(&jobSequence, 1)
	timestamp := time.Now().Format("20060102_150405")
	taskID := fmt.Sprintf("video_%s_%d", time.Now().Format("20060102150405"), jobID)
	inputName := fmt.Sprintf("%s_%d%s", timestamp, jobID, originalExt)
	outputName := fmt.Sprintf("%s_%d.%s", safeBaseName, jobID, targetFormat)

	inputPath := filepath.Join(uploadDir, inputName)
	outputPath := filepath.Join(outputDir, outputName)

	args, err := buildFFmpegArgs(inputPath, outputPath, targetFormat)
	if err != nil {
		return VideoJob{}, err
	}

	return VideoJob{
		TaskID:          taskID,
		InputPath:       inputPath,
		OutputPath:      outputPath,
		TargetFormat:    targetFormat,
		OriginalName:    fileHeader.Filename,
		OriginalExt:     originalExt,
		SafeBaseName:    safeBaseName,
		FFmpegArguments: args,
	}, nil
}

// CreateVideoTaskRecord 写入初始任务记录。
func CreateVideoTaskRecord(job VideoJob) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	record := store.VideoTaskRecord{
		TaskID:         job.TaskID,
		ToolType:       "video",
		OriginalName:   job.OriginalName,
		TargetFormat:   job.TargetFormat,
		Status:         "queued",
		Progress:       0,
		InputPath:      job.InputPath,
		OutputPath:     job.OutputPath,
		FFmpegStrategy: codecStrategyName(job.TargetFormat),
		OutputSizeMB:   0,
		ErrorMessage:   nil,
		LatestMessage:  stringPtr("任务已创建，等待进入转码队列"),
		FileDeleted:    false,
		FileDeletedAt:  nil,
		CreatedAt:      time.Now(),
		StartedAt:      nil,
		FinishedAt:     nil,
		UpdatedAt:      time.Now(),
	}

	return store.InsertVideoTask(ctx, record)
}

// StartVideoTranscodeTask 后台执行视频任务。
func StartVideoTranscodeTask(job VideoJob) {
	go func() {
		_ = runVideoTask(job)
	}()
}

// GetVideoTask 查询单个任务。
func GetVideoTask(taskID string) (store.VideoTaskView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	record, err := store.GetVideoTaskByID(ctx, taskID)
	if err != nil {
		return store.VideoTaskView{}, err
	}

	return toVideoTaskView(record), nil
}

// ListVideoTasks 查询最近任务。
func ListVideoTasks(limit int) ([]store.VideoTaskView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	records, err := store.ListRecentVideoTasks(ctx, limit)
	if err != nil {
		return nil, err
	}

	result := make([]store.VideoTaskView, 0, len(records))
	for _, record := range records {
		result = append(result, toVideoTaskView(record))
	}
	return result, nil
}

// CleanupVideoTaskFiles 清理已结束任务的文件。
func CleanupVideoTaskFiles(taskID string) (store.VideoTaskView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	record, err := store.GetVideoTaskByID(ctx, taskID)
	if err != nil {
		return store.VideoTaskView{}, err
	}

	if record.Status != "succeeded" && record.Status != "failed" {
		return store.VideoTaskView{}, errors.New("仅支持清理已结束的任务文件")
	}

	if record.FileDeleted {
		return toVideoTaskView(record), nil
	}

	if record.InputPath != "" {
		_ = removeFileIfExists(record.InputPath)
	}
	if record.OutputPath != "" {
		_ = removeFileIfExists(record.OutputPath)
	}

	cleanupTime := time.Now()
	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := store.MarkVideoTaskDeletedByID(ctx, taskID, cleanupTime, "文件已手动清理，下载链接失效"); err != nil {
		return store.VideoTaskView{}, err
	}

	updatedRecord, err := store.GetVideoTaskByID(ctx, taskID)
	if err != nil {
		return store.VideoTaskView{}, err
	}

	return toVideoTaskView(updatedRecord), nil
}

// ResolveOutputFile 定位可下载的视频结果文件。
func ResolveOutputFile(filename string) (string, error) {
	cleanName := filepath.Base(filename)
	fullPath := filepath.Join(outputDir, cleanName)

	if _, err := os.Stat(fullPath); err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("目标文件不存在或已被清理")
		}
		return "", fmt.Errorf("读取文件失败: %w", err)
	}

	return fullPath, nil
}

func runVideoTask(job VideoJob) error {
	startedAt := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	if err := store.UpdateVideoTaskRunning(ctx, job.TaskID, "任务已进入转码队列", startedAt); err != nil {
		cancel()
		return err
	}
	cancel()

	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return markVideoTaskFailed(job.TaskID, "未检测到 ffmpeg，请先在本机安装 ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		return markVideoTaskFailed(job.TaskID, "未检测到 ffprobe，无法计算转码进度")
	}

	transcodeSemaphore <- struct{}{}
	defer func() { <-transcodeSemaphore }()

	duration, _ := probeDuration(job.InputPath)
	cmd := exec.Command("ffmpeg", job.FFmpegArguments...)

	// 直接读取 ffmpeg 的 progress 输出，比分普通日志稳定。
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return markVideoTaskFailed(job.TaskID, "创建 ffmpeg progress 输出管道失败: "+err.Error())
	}

	if err := cmd.Start(); err != nil {
		return markVideoTaskFailed(job.TaskID, "启动 ffmpeg 失败: "+err.Error())
	}

	scanner := bufio.NewScanner(stdout)
	lastProgress := 0
	lastMessage := "FFmpeg 已启动，正在转码"
	_ = updateVideoTaskProgress(job.TaskID, lastProgress, lastMessage)

	currentOutTimeMS := int64(0)
	for scanner.Scan() {
		line := scanner.Text()
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}

		switch key {
		case "out_time_ms":
			parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
			if err == nil {
				currentOutTimeMS = parsed
				progress := progressFromOutTimeMS(currentOutTimeMS, duration)
				if progress > lastProgress {
					lastProgress = progress
					lastMessage = fmt.Sprintf("正在转码，当前进度约 %d%%", progress)
					_ = updateVideoTaskProgress(job.TaskID, progress, lastMessage)
				}
			}
		case "progress":
			if value == "end" {
				lastProgress = 99
				lastMessage = "编码已结束，正在收尾写入文件"
				_ = updateVideoTaskProgress(job.TaskID, lastProgress, lastMessage)
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return markVideoTaskFailed(job.TaskID, "读取 ffmpeg 进度失败: "+err.Error())
	}

	if err := cmd.Wait(); err != nil {
		return markVideoTaskFailed(job.TaskID, "ffmpeg 转码失败: "+err.Error())
	}

	info, err := os.Stat(job.OutputPath)
	if err != nil {
		return markVideoTaskFailed(job.TaskID, "读取输出文件信息失败: "+err.Error())
	}

	ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := store.UpdateVideoTaskSuccess(
		ctx,
		job.TaskID,
		codecStrategyName(job.TargetFormat),
		"转码完成，可以下载文件",
		float64(info.Size())/1024.0/1024.0,
		time.Now(),
	); err != nil {
		return err
	}

	return nil
}

func updateVideoTaskProgress(taskID string, progress int, latestMessage string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return store.UpdateVideoTaskProgress(ctx, taskID, progress, latestMessage)
}

func markVideoTaskFailed(taskID, message string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return store.UpdateVideoTaskFailed(ctx, taskID, message, "任务执行失败", time.Now())
}

func probeDuration(inputPath string) (float64, error) {
	cmd := exec.Command(
		"ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=noprint_wrappers=1:nokey=1",
		inputPath,
	)
	output, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	value := strings.TrimSpace(string(output))
	return strconv.ParseFloat(value, 64)
}

func progressFromOutTimeMS(outTimeMS int64, duration float64) int {
	if duration <= 0 {
		return 0
	}

	if outTimeMS <= 0 {
		return 0
	}

	seconds := float64(outTimeMS) / 1000000.0
	progress := int((seconds / duration) * 100)
	if progress < 0 {
		return 0
	}
	if progress > 99 {
		return 99
	}
	return progress
}

func toVideoTaskView(record store.VideoTaskRecord) store.VideoTaskView {
	outputName := ""
	downloadURL := ""
	fileDeleted := record.FileDeleted
	if record.OutputPath != "" && fileExists(record.OutputPath) && !fileDeleted {
		outputName = filepath.Base(record.OutputPath)
		downloadURL = "/downloads/videos/" + outputName
	}

	latestMessage := nullStringValue(record.LatestMessage)
	if fileDeleted && latestMessage == "" {
		latestMessage = "结果文件已被系统自动清理"
	}

	return store.VideoTaskView{
		TaskID:         record.TaskID,
		ToolType:       record.ToolType,
		OriginalName:   record.OriginalName,
		TargetFormat:   record.TargetFormat,
		Status:         record.Status,
		Progress:       record.Progress,
		DownloadURL:    downloadURL,
		OutputName:     outputName,
		FFmpegStrategy: record.FFmpegStrategy,
		OutputSizeMB:   record.OutputSizeMB,
		ErrorMessage:   nullStringValue(record.ErrorMessage),
		LatestMessage:  latestMessage,
		FileDeleted:    fileDeleted,
		FileDeletedAt:  nullTimeValue(record.FileDeletedAt),
		CreatedAt:      record.CreatedAt.Format("2006-01-02 15:04:05"),
		StartedAt:      nullTimeValue(record.StartedAt),
		FinishedAt:     nullTimeValue(record.FinishedAt),
	}
}

func nullStringValue(value *string) string {
	if value != nil {
		return *value
	}
	return ""
}

func nullTimeValue(value *time.Time) string {
	if value != nil {
		return value.Format("2006-01-02 15:04:05")
	}
	return ""
}

func stringPtr(value string) *string {
	return &value
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func removeFileIfExists(path string) error {
	if path == "" {
		return nil
	}
	if !fileExists(path) {
		return nil
	}
	return os.Remove(path)
}

func ensureDirectories() error {
	if err := os.MkdirAll(uploadDir, 0o755); err != nil {
		return fmt.Errorf("创建上传目录失败: %w", err)
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("创建输出目录失败: %w", err)
	}
	return nil
}

func isSupportedFormat(format string) bool {
	for _, item := range SupportedFormats() {
		if item == format {
			return true
		}
	}
	return false
}

// buildFFmpegArgs 按目标格式拼接 ffmpeg 参数。
func buildFFmpegArgs(inputPath, outputPath, targetFormat string) ([]string, error) {
	args := []string{
		"-y",
		"-progress", "pipe:1",
		"-nostats",
		"-i", inputPath,
	}

	switch targetFormat {
	case "mp4", "mov", "mkv":
		args = append(args, "-c:v", "h264_videotoolbox", "-c:a", "aac", outputPath)
	case "avi":
		args = append(args, "-c:v", "mpeg4", "-q:v", "5", "-c:a", "mp3", outputPath)
	case "webm":
		// WebM 走软件编码，参数尽量保守一点。
		args = append(args,
			"-c:v", "libvpx-vp9",
			"-row-mt", "1",
			"-deadline", "good",
			"-cpu-used", "4",
			"-crf", "36",
			"-b:v", "0",
			"-threads", "4",
			"-c:a", "libopus",
			outputPath,
		)
	default:
		return nil, errors.New("无法为该格式构建 ffmpeg 参数")
	}

	return args, nil
}

func codecStrategyName(targetFormat string) string {
	switch targetFormat {
	case "mp4", "mov", "mkv":
		return "h264_videotoolbox + aac"
	case "avi":
		return "mpeg4 + mp3"
	case "webm":
		return "libvpx-vp9(cpu-used=4) + libopus"
	default:
		return "unknown"
	}
}

// sanitizeFilename 只保留一组较安全的文件名字符。
func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}

	var builder strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
			builder.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			builder.WriteRune(r)
		case r >= '0' && r <= '9':
			builder.WriteRune(r)
		case r == '-' || r == '_':
			builder.WriteRune(r)
		case r == ' ':
			builder.WriteRune('_')
		}
	}

	return strings.Trim(builder.String(), "_")
}
