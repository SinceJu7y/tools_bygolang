package handler

import (
	"net/http"
	"strconv"

	"github.com/SinceJu7y/tools_bygolang/service"
	"github.com/gin-gonic/gin"
)

// TaskCenterPageHandler 渲染任务中心页面。
func TaskCenterPageHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "task_center.html", nil)
}

// TaskCenterListHandler 返回任务中心数据。
func TaskCenterListHandler(c *gin.Context) {
	limitValue := c.DefaultQuery("limit", "20")
	limit, err := strconv.Atoi(limitValue)
	if err != nil || limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	tasks, err := service.ListAllTasks(limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"tasks": tasks})
}

// TaskCenterCleanupHandler 从任务中心清理任务文件。
func TaskCenterCleanupHandler(c *gin.Context) {
	taskID := c.Param("taskID")
	task, err := service.CleanupGenericTaskFiles(taskID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "文件已手动清理",
		"task":    task,
	})
}
