package handler

import (
	"net/http"

	"github.com/SinceJu7y/tools_bygolang/service"
	"github.com/gin-gonic/gin"
)

// LinkPageHandler 渲染链接解析页面。
func LinkPageHandler(c *gin.Context) {
	c.HTML(http.StatusOK, "link_parser.html", nil)
}

// LinkParseHandler 解析抖音 / TikTok 分享文本。
func LinkParseHandler(c *gin.Context) {
	rawText := c.PostForm("raw_text")
	if rawText == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入分享文案或链接"})
		return
	}

	result, err := service.ParseShortVideoLink(rawText)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}
