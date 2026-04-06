package service

import (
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
)

const (
	pdfUploadDir = "storage/pdfs/uploads"
	pdfOutputDir = "storage/pdfs/outputs"
)

var pdfJobSequence uint64

// PDFMergeJob 描述一次 PDF 合并任务。
type PDFMergeJob struct {
	TaskID        string
	InputPaths    []string
	OutputPath    string
	OriginalNames []string
}

// PDFMergeResult 保存合并结果信息。
type PDFMergeResult struct {
	OutputPath   string
	OutputSizeMB string
	LibraryName  string
	MergedFiles  []string
}

// PreparePDFMergeJob 校验上传内容并准备输出路径。
func PreparePDFMergeJob(files []*multipart.FileHeader) (PDFMergeJob, error) {
	if len(files) < 2 {
		return PDFMergeJob{}, errors.New("至少需要上传 2 个 PDF 文件")
	}

	if err := ensurePDFDirectories(); err != nil {
		return PDFMergeJob{}, err
	}

	jobID := atomic.AddUint64(&pdfJobSequence, 1)
	timestamp := time.Now().Format("20060102_150405")

	inputPaths := make([]string, 0, len(files))
	originalNames := make([]string, 0, len(files))

	for index, fileHeader := range files {
		if strings.ToLower(filepath.Ext(fileHeader.Filename)) != ".pdf" {
			return PDFMergeJob{}, fmt.Errorf("第 %d 个文件不是 PDF", index+1)
		}

		safeName := sanitizeFilename(strings.TrimSuffix(fileHeader.Filename, filepath.Ext(fileHeader.Filename)))
		if safeName == "" {
			safeName = fmt.Sprintf("pdf_%d", index+1)
		}

		inputName := fmt.Sprintf("%s_%d_%d.pdf", timestamp, jobID, index+1)
		inputPaths = append(inputPaths, filepath.Join(pdfUploadDir, inputName))
		originalNames = append(originalNames, safeName)
	}

	outputName := fmt.Sprintf("merged_%s_%d.pdf", timestamp, jobID)
	return PDFMergeJob{
		TaskID:        taskIDForTool("pdf", jobID),
		InputPaths:    inputPaths,
		OutputPath:    filepath.Join(pdfOutputDir, outputName),
		OriginalNames: originalNames,
	}, nil
}

// MergePDF 使用 qpdf 合并多个 PDF。
func MergePDF(job PDFMergeJob) (PDFMergeResult, error) {
	if _, err := exec.LookPath("qpdf"); err != nil {
		return PDFMergeResult{}, errors.New("未检测到 qpdf，请先通过 Homebrew 安装 qpdf")
	}

	args := []string{"--empty", "--pages"}
	args = append(args, job.InputPaths...)
	args = append(args, "--", job.OutputPath)

	cmd := exec.Command("qpdf", args...)
	if output, err := cmd.CombinedOutput(); err != nil {
		return PDFMergeResult{}, fmt.Errorf("%w，qpdf 输出: %s", err, strings.TrimSpace(string(output)))
	}

	info, err := os.Stat(job.OutputPath)
	if err != nil {
		return PDFMergeResult{}, fmt.Errorf("读取合并后的 PDF 失败: %w", err)
	}

	return PDFMergeResult{
		OutputPath:   job.OutputPath,
		OutputSizeMB: fmt.Sprintf("%.2f MB", float64(info.Size())/1024.0/1024.0),
		LibraryName:  "qpdf",
		MergedFiles:  job.OriginalNames,
	}, nil
}

// CreatePDFTaskRecord 写入 PDF 任务记录。
func CreatePDFTaskRecord(job PDFMergeJob, result PDFMergeResult) error {
	outputSizeMB, _ := parseSizeMB(result.OutputSizeMB)
	return createCompletedToolTaskRecord(
		"pdf",
		job.TaskID,
		strings.Join(job.OriginalNames, ", "),
		"pdf",
		strings.Join(job.InputPaths, ","),
		job.OutputPath,
		result.LibraryName,
		outputSizeMB,
		"PDF 合并完成，可以下载文件",
	)
}

// ResolvePDFOutput 定位可下载的 PDF 结果文件。
func ResolvePDFOutput(filename string) (string, error) {
	cleanName := filepath.Base(filename)
	fullPath := filepath.Join(pdfOutputDir, cleanName)
	if _, err := os.Stat(fullPath); err != nil {
		if os.IsNotExist(err) {
			return "", errors.New("目标 PDF 不存在或已被清理")
		}
		return "", fmt.Errorf("读取 PDF 失败: %w", err)
	}
	return fullPath, nil
}

func ensurePDFDirectories() error {
	if err := os.MkdirAll(pdfUploadDir, 0o755); err != nil {
		return fmt.Errorf("创建 PDF 上传目录失败: %w", err)
	}
	if err := os.MkdirAll(pdfOutputDir, 0o755); err != nil {
		return fmt.Errorf("创建 PDF 输出目录失败: %w", err)
	}
	return nil
}

func parseSizeMB(value string) (float64, error) {
	cleaned := strings.TrimSpace(strings.TrimSuffix(value, "MB"))
	return strconv.ParseFloat(strings.TrimSpace(cleaned), 64)
}
