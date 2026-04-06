package handler

import (
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/SinceJu7y/tools_bygolang/service"
	"github.com/gin-gonic/gin"
)

const maxImageUploadSize int64 = 100 * 1024 * 1024

// ImagePageData 是图片页模板数据。
type ImagePageData struct {
	Formats []string
	MaxSize string
}

// ImagePageHandler 渲染图片转换页面。
func ImagePageHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "image_converter.html", ImagePageData{
		Formats: service.SupportedImageFormats(),
		MaxSize: "100MB",
	})
}

// ImageConvertHandler 处理图片上传和转换。
func ImageConvertHandler(c *gin.Context) {
	if c.Request.ContentLength > maxImageUploadSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "上传图片超过 100MB 限制"})
		return
	}

	targetFormat := c.PostForm("target_format")
	if targetFormat == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择目标图片格式"})
		return
	}

	imageFile, err := c.FormFile("image_file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择需要转换的图片"})
		return
	}

	if imageFile.Size > maxImageUploadSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "上传图片超过 100MB 限制"})
		return
	}

	job, err := service.PrepareImageJob(imageFile, targetFormat)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := c.SaveUploadedFile(imageFile, job.InputPath); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存上传图片失败: " + err.Error()})
		return
	}

	result, err := service.ConvertImage(job)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "图片转换失败: " + err.Error()})
		return
	}

	if err := service.CreateImageTaskRecord(job, result); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "写入图片任务记录失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "图片转换成功",
		"task_id":        job.TaskID,
		"original_name":  imageFile.Filename,
		"target_format":  targetFormat,
		"output_name":    filepath.Base(result.OutputPath),
		"download_url":   "/downloads/images/" + filepath.Base(result.OutputPath),
		"output_size_mb": strconv.FormatFloat(result.OutputSizeMB, 'f', 2, 64),
		"tool_strategy":  result.StrategyName,
	})
}

// ImageDownloadHandler 提供图片结果下载。
func ImageDownloadHandler(c *gin.Context) {
	filename := c.Param("filename")
	fullPath, err := service.ResolveImageOutput(filename)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.FileAttachment(fullPath, filepath.Base(fullPath))
}
