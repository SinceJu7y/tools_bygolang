package handler

import (
	"net/http"
	"path/filepath"

	"github.com/SinceJu7y/tools_bygolang/service"
	"github.com/gin-gonic/gin"
)

const maxPDFUploadSize int64 = 200 * 1024 * 1024

// PDFPageHandler 渲染 PDF 合并页面。
func PDFPageHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "pdf_merger.html", gin.H{
		"MaxSize":  "单文件建议不超过 50MB，总大小建议不超过 200MB",
		"MinFiles": 2,
	})
}

// PDFMergeHandler 处理 PDF 合并请求。
func PDFMergeHandler(c *gin.Context) {
	if c.Request.ContentLength > maxPDFUploadSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": "上传内容超过 200MB 限制"})
		return
	}

	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取上传表单失败: " + err.Error()})
		return
	}

	files := form.File["pdf_files"]
	job, err := service.PreparePDFMergeJob(files)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	for index, fileHeader := range files {
		if err := c.SaveUploadedFile(fileHeader, job.InputPaths[index]); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "保存上传 PDF 失败: " + err.Error()})
			return
		}
	}

	result, err := service.MergePDF(job)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "PDF 合并失败: " + err.Error()})
		return
	}

	if err := service.CreatePDFTaskRecord(job, result); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "写入 PDF 任务记录失败: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":      "PDF 合并成功",
		"task_id":      job.TaskID,
		"file_count":   len(files),
		"output_name":  filepath.Base(result.OutputPath),
		"download_url": "/downloads/pdfs/" + filepath.Base(result.OutputPath),
		"output_size":  result.OutputSizeMB,
		"library_name": result.LibraryName,
		"merged_files": result.MergedFiles,
	})
}

// PDFDownloadHandler 提供合并后的 PDF 下载。
func PDFDownloadHandler(c *gin.Context) {
	filename := c.Param("filename")
	fullPath, err := service.ResolvePDFOutput(filename)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.FileAttachment(fullPath, filepath.Base(fullPath))
}
