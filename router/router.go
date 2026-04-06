package router

import (
	"github.com/SinceJu7y/tools_bygolang/handler"
	"github.com/gin-gonic/gin"
)

// SetupRouter 注册页面、API 和下载路由。
func SetupRouter() *gin.Engine {
	r := gin.Default()

	// 大文件上传时尽量走临时文件，避免长期占用内存。
	r.MaxMultipartMemory = 8 << 20

	r.LoadHTMLGlob("templates/*")

	r.GET("/", handler.HomeHandler)
	r.GET("/tools/task-center", handler.TaskCenterPageHandler)
	r.GET("/tools/video-converter", handler.VideoPageHandler)
	r.GET("/tools/image-converter", handler.ImagePageHandler)
	r.GET("/tools/pdf-merger", handler.PDFPageHandler)
	r.GET("/tools/link-parser", handler.LinkPageHandler)
	r.GET("/downloads/videos/:filename", handler.DownloadHandler)
	r.GET("/downloads/images/:filename", handler.ImageDownloadHandler)
	r.GET("/downloads/pdfs/:filename", handler.PDFDownloadHandler)

	api := r.Group("/api")
	{
		api.POST("/tools/video-converter/convert", handler.VideoConvertHandler)
		api.GET("/tools/video-converter/tasks", handler.VideoTaskListHandler)
		api.GET("/tools/video-converter/tasks/:taskID", handler.VideoTaskStatusHandler)
		api.POST("/tools/video-converter/tasks/:taskID/cleanup", handler.VideoTaskCleanupHandler)
		api.GET("/tools/task-center/tasks", handler.TaskCenterListHandler)
		api.POST("/tools/task-center/tasks/:taskID/cleanup", handler.TaskCenterCleanupHandler)
		api.POST("/tools/image-converter/convert", handler.ImageConvertHandler)
		api.POST("/tools/pdf-merger/merge", handler.PDFMergeHandler)
		api.POST("/tools/link-parser/parse", handler.LinkParseHandler)
	}

	return r
}
