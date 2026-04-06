package handler

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/SinceJu7y/tools_bygolang/service"
	"github.com/gin-gonic/gin"
)

const maxUploadSize int64 = 5 * 1024 * 1024 * 1024

// ToolCard 是首页上的工具卡片。
type ToolCard struct {
	Name        string
	Slug        string
	Description string
	Tags        []string
}

// VideoPageData 是视频页模板数据。
type VideoPageData struct {
	Formats []string
	MaxSize string
}

// HomeHandler 渲染工具首页。
func HomeHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "index.html", gin.H{
		"title": "Go Toolbox",
		"tools": []ToolCard{
			{
				Name:        "统一任务中心",
				Slug:        "task-center",
				Description: "统一查看视频转换、图片转换、PDF 合并等工具任务记录，并支持手动清理结果文件。",
				Tags:        []string{"MySQL", "任务中心", "文件清理"},
			},
			{
				Name:        "在线视频格式转换",
				Slug:        "video-converter",
				Description: "基于 Go + FFmpeg 的视频格式转换工具，适合作为小工具站点的第一个核心能力。",
				Tags:        []string{"Gin", "FFmpeg", "大文件上传", "Mac 硬件加速"},
			},
			{
				Name:        "图片格式转换",
				Slug:        "image-converter",
				Description: "使用 macOS 自带 sips 命令完成常见图片格式互转，适合展示命令编排与文件处理能力。",
				Tags:        []string{"sips", "图片处理", "格式转换"},
			},
			{
				Name:        "PDF 合并",
				Slug:        "pdf-merger",
				Description: "上传多个 PDF 文件并在服务端按顺序合并，适合讲文件流、第三方库接入与任务输出。",
				Tags:        []string{"PDF", "多文件上传", "文档处理"},
			},
			{
				Name:        "抖音/TikTok 链接解析",
				Slug:        "link-parser",
				Description: "解析分享文本中的链接，识别平台、还原短链、提取视频 ID，做内容工具的第一步。",
				Tags:        []string{"URL", "短链解析", "内容工具"},
			},
		},
	})
}

// VideoPageHandler 渲染视频转换页面。
func VideoPageHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "video_converter.html", VideoPageData{
		Formats: service.SupportedFormats(),
		MaxSize: "5GB",
	})
}

// VideoConvertHandler 创建视频转换任务。
func VideoConvertHandler(c *gin.Context) {
	if c.Request.ContentLength > maxUploadSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "上传文件超过 5GB 限制"})
		return
	}

	targetFormat := c.PostForm("target_format")
	if targetFormat == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择目标格式"})
		return
	}

	videoFile, err := c.FormFile("video_file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择需要转换的视频文件"})
		return
	}

	// 再校验一次，避免上游没有正确带 Content-Length。
	if videoFile.Size > maxUploadSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "上传文件超过 5GB 限制"})
		return
	}

	job, err := service.PrepareUpload(videoFile, targetFormat)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := c.SaveUploadedFile(videoFile, job.InputPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存上传文件失败: " + err.Error()})
		return
	}

	if err := service.CreateVideoTaskRecord(job); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建任务记录失败: " + err.Error()})
		return
	}

	service.StartVideoTranscodeTask(job)

	c.JSON(http.StatusAccepted, gin.H{
		"message":       "任务已创建，后台正在处理",
		"task_id":       job.TaskID,
		"original_name": videoFile.Filename,
		"target_format": targetFormat,
		"status":        "queued",
		"polling_url":   "/api/tools/video-converter/tasks/" + job.TaskID,
	})
}

// VideoTaskStatusHandler 查询单个视频任务。
func VideoTaskStatusHandler(c *gin.Context) {
	taskID := c.Param("taskID")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 不能为空"})
		return
	}

	task, err := service.GetVideoTask(taskID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, task)
}

// VideoTaskListHandler 查询最近的视频任务。
func VideoTaskListHandler(c *gin.Context) {
	limitValue := c.DefaultQuery("limit", "10")
	limit, err := strconv.Atoi(limitValue)
	if err != nil || limit <= 0 {
		limit = 10
	}
	if limit > 30 {
		limit = 30
	}

	tasks, err := service.ListVideoTasks(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"tasks": tasks})
}

// VideoTaskCleanupHandler 清理已结束任务的文件。
func VideoTaskCleanupHandler(c *gin.Context) {
	taskID := c.Param("taskID")
	if taskID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "任务 ID 不能为空"})
		return
	}

	task, err := service.CleanupVideoTaskFiles(taskID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "文件已手动清理",
		"task":    task,
	})
}

// DownloadHandler 提供视频结果文件下载。
func DownloadHandler(c *gin.Context) {
	filename := c.Param("filename")
	if filename == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件名不能为空"})
		return
	}

	fullPath, err := service.ResolveOutputFile(filename)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filepath.Base(fullPath)))
	c.File(fullPath)
}
