# tools_bygolang

一个用 Go 写的小工具站点，当前包含视频格式转换、图片格式转换、PDF 合并、抖音/TikTok 链接解析，以及统一任务中心。

项目目标不是堆很多功能，而是把几个常见工具做成一个完整的 Web 应用，覆盖文件上传、命令编排、异步任务、任务持久化、文件清理和前端页面展示这些常见场景。

## 功能列表

### 1. 视频格式转换

- 支持上传最大 `5GB` 的视频文件
- 支持输出 `mp4`、`mov`、`mkv`、`avi`、`webm`
- 基于 `FFmpeg` 执行转码
- 视频任务走异步处理，前端轮询查看进度
- 任务状态、进度、错误信息、结果文件信息会持久化到 MySQL
- 支持手动清理输入文件和输出文件

### 2. 图片格式转换

- 支持常见图片格式互转
- 当前支持 `png`、`jpeg`、`tiff`、`heic`
- 基于 macOS 自带 `sips` 命令实现
- 转换完成后写入统一任务记录

### 3. PDF 合并

- 支持上传多个 PDF 按顺序合并
- 基于 `qpdf` 完成合并
- 合并结果可直接下载
- 合并记录写入统一任务中心

### 4. 抖音 / TikTok 链接解析

- 支持从整段分享文案中提取 URL
- 支持识别 Douyin / TikTok 平台
- 支持尝试还原短链跳转后的地址
- 支持提取视频 ID

### 5. 统一任务中心

- 统一查看视频、图片、PDF 工具的任务记录
- 展示任务状态、进度、策略、结果文件和清理状态
- 支持在任务中心手动清理任务文件

## 技术栈

- Go
- Gin
- GORM
- MySQL
- FFmpeg / FFprobe
- qpdf
- sips
- HTML + CSS + 原生 JavaScript

## 项目特点

- 视频转换采用异步任务模型，避免大文件请求长时间阻塞
- 通过 `ffmpeg -progress pipe:1` 解析转码进度，而不是依赖普通日志
- 数据库访问统一改成了 GORM，代码比原始 SQL 更容易维护
- 任务记录和文件生命周期打通，文件被自动清理或手动清理后，数据库状态会同步更新
- 首页、工具页、任务中心都做了单独页面，适合继续扩展更多小工具

## 运行环境

推荐环境：

- macOS
- Go `1.26.1`
- MySQL `8.x`

本项目当前默认按你的本地开发环境编写，特别是以下两点：

- 图片转换依赖 macOS 自带 `sips`
- PDF 合并依赖本机安装 `qpdf`

## 本地依赖

启动前请确认以下依赖可用：

```bash
ffmpeg -version
ffprobe -version
qpdf --version
sips --help
mysql --version
```

如果缺少 `ffmpeg` 或 `qpdf`，可以通过 Homebrew 安装：

```bash
brew install ffmpeg qpdf
```

## 数据库配置

项目默认使用以下 MySQL 配置：

```env
MYSQL_HOST=127.0.0.1
MYSQL_PORT=3306
MYSQL_USER=root
MYSQL_PASSWORD=123456
MYSQL_DATABASE=tools_bygolang
```

启动时会自动：

- 检查 MySQL 连接
- 自动创建数据库
- 使用 GORM 自动迁移任务表

## 文件清理配置

项目内置了存储清理器，会定时清理 `storage` 目录下的过期文件，并同步更新任务状态。

默认配置：

```env
STORAGE_RETENTION_HOURS=24
STORAGE_CLEANUP_INTERVAL_MINUTES=60
```

含义：

- 文件默认保留 24 小时
- 每 60 分钟扫描一次
- 服务启动时先执行一次清理

## 启动方式

在项目根目录执行：

```bash
go run main.go
```

启动后访问：

```text
http://localhost:8080
```

主要页面：

- `/`
- `/tools/video-converter`
- `/tools/image-converter`
- `/tools/pdf-merger`
- `/tools/link-parser`
- `/tools/task-center`

## 主要接口

### 视频工具

- `POST /api/tools/video-converter/convert`
- `GET /api/tools/video-converter/tasks`
- `GET /api/tools/video-converter/tasks/:taskID`
- `POST /api/tools/video-converter/tasks/:taskID/cleanup`

### 图片工具

- `POST /api/tools/image-converter/convert`

### PDF 工具

- `POST /api/tools/pdf-merger/merge`

### 链接解析

- `POST /api/tools/link-parser/parse`

### 任务中心

- `GET /api/tools/task-center/tasks`
- `POST /api/tools/task-center/tasks/:taskID/cleanup`

## 项目结构

```text
.
├── handler/      # HTTP 入口，处理参数校验和响应
├── router/       # 路由注册
├── service/      # 核心业务逻辑
├── store/        # GORM 数据访问层
├── templates/    # 页面模板
├── storage/      # 上传文件和输出文件
├── main.go       # 程序入口
└── README.md
```

## 当前实现说明

### 视频转换为什么单并发

视频转码非常吃 CPU 和 I/O，尤其在轻薄本上更明显。当前通过信号量把视频转码限制为单并发，优先保证机器可用性，而不是盲目追求吞吐。

### 为什么要做任务持久化

视频转换不是秒级请求，用户刷新页面或服务端处理耗时较长时，都需要一个可查询的任务状态。把任务写入 MySQL 后，可以很自然地支持：

- 任务列表
- 进度轮询
- 错误信息展示
- 文件清理状态同步

### 为什么要做文件清理

这类工具项目会持续产生临时文件和结果文件，如果不清理，磁盘会很快堆满。当前项目同时支持：

- 定时自动清理
- 页面手动清理
- 清理状态回写数据库

## 后续可以继续扩展的方向

- 给任务中心增加筛选和分页
- 给视频转换增加质量模式和编码参数选项
- 给图片和 PDF 工具也改成异步任务
- 增加用户系统和任务归属
- 接入对象存储，替代本地文件目录
- 增加单元测试和集成测试

## 说明

这个项目更偏向个人练手和面试展示场景，所以在保证功能完整的前提下，刻意保留了比较清晰的分层和可读性，便于继续扩展。
