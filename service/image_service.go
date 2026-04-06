package service

import (
	"errors"
	"fmt"
	"mime/multipart"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const (
	imageUploadDir = "storage/images/uploads"
	imageOutputDir = "storage/images/outputs"
)

var imageJobSequence uint64

// ImageJob 描述一次图片转换任务。
type ImageJob struct {
	TaskID         string
	InputPath      string
	OutputPath     string
	TargetFormat   string
	OriginalName   string
	OriginalExt    string
	SafeBaseName   string
	SipsFormatName string
}

// ImageResult 保存输出文件信息。
type ImageResult struct {
	OutputPath   string
	OutputSizeMB float64
	StrategyName string
}

// SupportedImageFormats 返回支持的图片格式。
func SupportedImageFormats() []string {
	return []string{"png", "jpeg", "tiff", "heic"}
}

// PrepareImageJob 生成图片任务所需的路径和元数据。
func PrepareImageJob(fileHeader *multipart.FileHeader, targetFormat string) (ImageJob, error) {
	targetFormat = strings.ToLower(strings.TrimSpace(targetFormat))
	if !isSupportedImageFormat(targetFormat) {
		return ImageJob{}, errors.New("暂不支持该图片格式")
	}

	if err := ensureImageDirectories(); err != nil {
		return ImageJob{}, err
	}

	originalExt := strings.ToLower(filepath.Ext(fileHeader.Filename))
	baseName := strings.TrimSuffix(fileHeader.Filename, originalExt)
	safeBaseName := sanitizeFilename(baseName)
	if safeBaseName == "" {
		safeBaseName = "image"
	}

	jobID := atomic.AddUint64(&imageJobSequence, 1)
	timestamp := time.Now().Format("20060102_150405")
	inputName := fmt.Sprintf("%s_%d%s", timestamp, jobID, originalExt)
	outputName := fmt.Sprintf("%s_%d.%s", safeBaseName, jobID, targetFormat)

	return ImageJob{
		TaskID:         taskIDForTool("image", jobID),
		InputPath:      filepath.Join(imageUploadDir, inputName),
		OutputPath:     filepath.Join(imageOutputDir, outputName),
		TargetFormat:   targetFormat,
		OriginalName:   fileHeader.Filename,
		OriginalExt:    originalExt,
		SafeBaseName:   safeBaseName,
		SipsFormatName: mapSipsFormat(targetFormat),
	}, nil
}

// ConvertImage 使用 macOS 的 sips 完成图片转换。
func ConvertImage(job ImageJob) (ImageResult, error) {
	if _, err := exec.LookPath("sips"); err != nil {
		return ImageResult{}, errors.New("未检测到 sips 命令，该功能仅支持在 macOS 上运行")
	}

	cmd := exec.Command("sips", "-s", "format", job.SipsFormatName, job.InputPath, "--out", job.OutputPath)
	if output, err := cmd.CombinedOutput(); err != nil {
		return ImageResult{}, fmt.Errorf("%w，sips 输出: %s", err, strings.TrimSpace(string(output)))
	}

	info, err := os.Stat(job.OutputPath)
	if err != nil {
		return ImageResult{}, fmt.Errorf("读取转换后图片失败: %w", err)
	}

	return ImageResult{
		OutputPath:   job.OutputPath,
		OutputSizeMB: float64(info.Size()) / 1024.0 / 1024.0,
		StrategyName: "macOS sips",
	}, nil
}

// CreateImageTaskRecord 写入图片任务记录。
func CreateImageTaskRecord(job ImageJob, result ImageResult) error {
	return createCompletedToolTaskRecord(
		"image",
		job.TaskID,
		job.OriginalName,
		job.TargetFormat,
		job.InputPath,
		job.OutputPath,
		result.StrategyName,
		result.OutputSizeMB,
		"图片转换完成，可以下载文件",
	)
}

// ResolveImageOutput 定位可下载的图片结果文件。
func ResolveImageOutput(filename string) (string, error) {
	cleanName := filepath.Base(filename)
	fullPath := filepath.Join(imageOutputDir, cleanName)
	if _, err := os.Stat(fullPath); err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("目标图片不存在或已被清理")
		}
		return "", fmt.Errorf("读取图片失败: %w", err)
	}
	return fullPath, nil
}

func ensureImageDirectories() error {
	if err := os.MkdirAll(imageUploadDir, 0o755); err != nil {
		return fmt.Errorf("创建图片上传目录失败: %w", err)
	}
	if err := os.MkdirAll(imageOutputDir, 0o755); err != nil {
		return fmt.Errorf("创建图片输出目录失败: %w", err)
	}
	return nil
}

func isSupportedImageFormat(format string) bool {
	for _, item := range SupportedImageFormats() {
		if item == format {
			return true
		}
	}
	return false
}

func mapSipsFormat(format string) string {
	switch format {
	case "jpeg":
		return "jpeg"
	case "png":
		return "png"
	case "tiff":
		return "tiff"
	case "heic":
		return "heic"
	default:
		return format
	}
}
