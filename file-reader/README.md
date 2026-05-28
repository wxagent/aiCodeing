# 文件预览系统

基于 Go + Gin 的轻量级文件预览服务，支持多种常见格式的在线预览，可通过 `/open` 接口加载远程 URL 或本地文件。

## 功能特性

- **图片预览** — JPG / PNG / GIF / WebP / SVG / BMP / ICO
- **视频播放** — MP4 / WebM / OGG / MOV / AVI / MKV
- **文档预览**
  - **PDF** — 浏览器内嵌 iframe
  - **Markdown** — 渲染为 HTML（Goldmark），支持 GFM 表格、任务列表
  - **Excel** (.xlsx / .xls) — 多 Sheet 切换、合并单元格、样式、列宽适配
  - **Word** (.docx) — 客户端 Mammoth.js 渲染
  - **PPTX** — 客户端幻灯片渲染，支持箭头翻页，自动降级到服务端彩色文本
  - **纯文本 / 代码** — Highlight.js 语法高亮（约 100 种语言）
- **压缩包浏览** — ZIP / JAR / TAR / TAR.GZ / TGZ 目录树，点选内嵌文件预览
- **通用文件入口** — 通过 `/open?url=...` 加载远程 URL 或本地路径，走完整预览流程
- **全屏预览** — `/view/` 路由提供沉浸式全屏视图

## 配置

通过 `config.json` 文件配置，文件不存在时使用默认配置（全部开放）。

### config.json

```json
{
  "routes": ["open"],
  "port": ":8014",
  "cache_ttl": 60,
  "cache_max_size": 500
}
```

| 字段 | 类型 | 默认值 | 说明 |
|------|------|--------|------|
| `routes` | string[] | `["all"]` | 启用的路由组，`["all"]` 表示全部 |
| `port` | string | `":8014"` | 监听端口 |
| `cache_ttl` | int | `60` | `/open` 缓存文件保留时间（分钟） |
| `cache_max_size` | int | `500` | `/open` 缓存目录最大磁盘占用（MB） |

### 路由组

| 组名 | 包含的路由 | 说明 |
|------|-----------|------|
| `index` | `GET /` | 上传页面 |
| `upload` | `POST /upload` | 文件上传 |
| `preview` | `GET /preview/:filename` | 受限预览页（含导航头） |
| `view` | `GET /view/:filename`, `GET /raw/:filename`, `GET /preview-zip/:filename`, `GET /preview-tar/:filename` | 全屏预览、原始文件、压缩包内文件 |
| `api` | `GET /api/pptx-text/:filename`, `GET /api/pptx-html/:filename` | PPTX 降级 API |
| `open` | `GET /open` | 通用文件入口（远程 URL / 本地路径） |
| `all` | 所有路由 | 等价于不配置 |

> `static`（静态资源）始终挂载，不受 `routes` 控制。

### 配置示例

```json
// 仅暴露通用文件入口（远程 + 本地）
{ "routes": ["open"], "port": ":8014" }

// 通用入口 + 上传与查看
{ "routes": ["open", "upload", "view"], "port": ":8014" }

// 全部开放（默认）
{ "routes": ["all"], "port": ":8014" }
```

### 环境变量（优先级高于配置文件）

| 变量 | 说明 |
|------|------|
| `ROUTES` | 覆盖 `routes`，逗号分隔，如 `ROUTES=open,upload` |
| `PORT` | 覆盖 `port`，如 `PORT=9090` |

```bash
# 环境变量临时覆盖
ROUTES=open,view PORT=9090 ./preview-server
```

## 接口说明

### `GET /`
上传页面。需 `index` 组。

### `POST /upload`
上传文件。需 `upload` 组。
- 表单字段: `file`
- 限制: 50MB
- 重定向至 `/preview/{filename}`

### `GET /open?url=<远程URL|本地路径>`
通用文件入口，加载远程 URL 或本地文件系统路径并预览。需 `open` 组。
- 远程 URL（`http://` / `https://`） — 自动下载，120 秒超时，50MB 上限
- 本地路径（如 `/data/1.jpg`） — 直接读取，50MB 上限
- 缓存去重：相同资源重复请求不重复下载/复制
- 文件以 `cache_{hash}_{name}` 命名，定期自动淘汰
- 重定向至 `/view/{cached_filename}`，走完整预览流程

### `GET /preview/:filename`
文件预览页（带导航头）。需 `preview` 组。
- 根据扩展名自动选择渲染方式
- 支持: markdown / docx / pptx / excel / pdf / image / video / html / zip / tar / code / text

### `GET /view/:filename`
全屏预览页（无导航头）。需 `view` 组。
- 图片、视频、PDF、HTML 直接输出文件本身
- 其余类型使用全屏模板渲染
- 支持 `?path=` 参数浏览压缩包内文件

### `GET /raw/:filename`
直接返回文件原始字节。需 `view` 组。

### `GET /preview-zip/:filename`
ZIP/JAR 内单个文件预览。需 `view` 组。`?path=` 指定条目路径。

### `GET /preview-tar/:filename`
TAR/TGZ 内单个文件预览。需 `view` 组。`?path=` 指定条目路径。

### `GET /api/pptx-text/:filename`
PPTX 纯文本提取。需 `api` 组。

### `GET /api/pptx-html/:filename`
PPTX 带颜色 HTML。需 `api` 组。

## 缓存淘汰机制

`/open` 接口下载的文件缓存在 `uploads/` 目录，以 `cache_` 前缀命名。后台协程定期清理：

| 策略 | 默认值 | 说明 |
|------|--------|------|
| TTL 过期 | 60 分钟 | 超过时限的缓存文件自动删除 |
| 磁盘上限 | 500 MB | 总大小超限时删除最旧文件，直到低于上限 |
| 扫描间隔 | TTL / 2 | 默认每 30 分钟扫描一次 |

仅淘汰 `cache_*` 文件，用户上传的文件不受影响。

## 快速开始

```bash
# 默认配置启动（所有接口可用）
cd src/view
go run .

# 仅开放通用文件入口
# config.json: {"routes": ["open"], "port": ":8014"}
go run .

# 构建二进制
go build -o preview-server .
```

## 部署场景

### 仅通用文件入口（远程 + 本地）

```json
{ "routes": ["open"], "port": ":8014" }
```

通过 `http://host:8014/open?url=http://example.com/file.pdf` 或 `http://host:8014/open?url=/data/1.jpg` 预览。

### 内网文件共享（上传 + 预览）

```json
{ "routes": ["open", "upload", "view"], "port": ":8014" }
```

### 完全开放

```json
{ "routes": ["all"], "port": ":8014" }
// 或不创建 config.json，使用默认配置
```

## 技术栈

- **后端**: Go 1.22+, Gin, excelize, Goldmark
- **前端**: Highlight.js, Mammoth.js, pptx-preview
- **架构**: 服务端渲染为主，部分格式客户端渲染
