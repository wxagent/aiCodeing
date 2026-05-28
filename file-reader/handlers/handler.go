package handlers

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filepreview/services"

	"github.com/gin-gonic/gin"
)

// ShowDownload 控制预览页是否显示下载按钮，由 main 包根据配置设置
var ShowDownload bool

// Index 显示上传页面
func Index(c *gin.Context) {
	c.HTML(http.StatusOK, "index.html", gin.H{
		"title": "文件预览系统",
	})
}

// Upload 处理文件上传
func Upload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 50<<20)

	file, err := c.FormFile("file")
	if err != nil {
		c.String(http.StatusBadRequest, "上传失败: %v", err)
		return
	}

	archiveExt := services.GetArchiveExt(file.Filename)
	ext := archiveExt
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(file.Filename))
	}
	if !isAllowedExt(ext) {
		c.String(http.StatusBadRequest, "不支持的文件格式: %s", ext)
		return
	}

	origName := file.Filename
	safeName := fmt.Sprintf("%d_%s", time.Now().UnixNano(), origName)
	safeName = strings.ReplaceAll(safeName, "..", "")
	safeName = strings.ReplaceAll(safeName, "/", "")
	safeName = strings.ReplaceAll(safeName, "\\", "")

	savePath := filepath.Join("uploads", safeName)
	if err := c.SaveUploadedFile(file, savePath); err != nil {
		c.String(http.StatusInternalServerError, "保存文件失败: %v", err)
		return
	}

	c.Redirect(http.StatusFound, "/preview/"+safeName)
}

// Preview 预览文件内容
func Preview(c *gin.Context) {
	filename := c.Param("filename")
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}

	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}

	archiveExt := services.GetArchiveExt(filename)
	ext := archiveExt
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(filename))
	}

	displayName := filename
	if idx := strings.Index(filename, "_"); idx > 0 {
		displayName = filename[idx+1:]
	}

	var content interface{}
	var previewType string
	lang := ""

	switch ext {
	case ".md", ".markdown":
		mdContent, err := os.ReadFile(filePath)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取文件失败")
			return
		}
		htmlContent, err := services.RenderMarkdown(string(mdContent))
		if err != nil {
			c.String(http.StatusInternalServerError, "渲染 Markdown 失败: %v", err)
			return
		}
		content = template.HTML(htmlContent)
		previewType = "markdown"

	case ".docx":
		previewType = "docx"

	case ".pptx":
		previewType = "pptx"

	case ".ppt":
		content = "（旧版 PPT 格式暂不支持直接预览，请转换为 PPTX 格式后上传）"
		previewType = "text"

	case ".xlsx", ".xls":
		html, err := services.ExcelToHTML(filePath)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取 Excel 失败: %v", err)
			return
		}
		content = template.HTML(html)
		previewType = "excel"

	case ".pdf":
		previewType = "pdf"

	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp", ".ico":
		previewType = "image"

	case ".mp4", ".webm", ".ogg", ".mov", ".avi", ".mkv":
		previewType = "video"

	case ".html", ".htm":
		previewType = "html"

	case ".zip", ".jar":
		html, err := services.ListZip(filePath, filename)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取压缩文件失败: %v", err)
			return
		}
		content = template.HTML(html)
		previewType = "archive"

	case ".tar", ".tar.gz", ".tgz":
		html, err := services.ListTar(filePath, filename)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取压缩文件失败: %v", err)
			return
		}
		content = template.HTML(html)
		previewType = "archive"

	case ".gz":
		data, err := services.DecompressGzip(filePath)
		if err != nil {
			c.String(http.StatusInternalServerError, "解压 gzip 失败: %v", err)
			return
		}
		content = string(data)
		previewType = "text"

	default:
		if codeLang, ok := services.CodeExtToLang[ext]; ok {
			data, err := os.ReadFile(filePath)
			if err != nil {
				c.String(http.StatusInternalServerError, "读取文件失败")
				return
			}
			content = string(data)
			previewType = "code"
			lang = codeLang
		} else {
			data, err := os.ReadFile(filePath)
			if err != nil {
				c.String(http.StatusInternalServerError, "读取文件失败")
				return
			}
			content = string(data)
			previewType = "text"
		}
	}

	c.HTML(http.StatusOK, "preview.html", gin.H{
		"title":        displayName,
		"content":      content,
		"previewType":  previewType,
		"filename":     filename,
		"language":     lang,
		"showDownload": ShowDownload,
	})
}

// FullPreview 全页面预览（无导航栏、无容器限制）
func FullPreview(c *gin.Context) {
	filename := c.Param("filename")
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}

	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}

	archiveExt := services.GetArchiveExt(filename)
	ext := archiveExt
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(filename))
	}

	displayName := filename
	if idx := strings.Index(filename, "_"); idx > 0 {
		displayName = filename[idx+1:]
	}

	// 支持压缩包内文件预览（?path= 参数）
	if entryPath := c.Query("path"); entryPath != "" {
		if strings.Contains(entryPath, "..") || strings.HasPrefix(entryPath, "/") {
			c.String(http.StatusBadRequest, "非法的路径")
			return
		}
		var data []byte
		var readErr error
		switch ext {
		case ".zip", ".jar":
			data, readErr = services.ReadZipEntry(filePath, entryPath)
		case ".tar", ".tar.gz", ".tgz":
			data, readErr = services.ReadTarEntry(filePath, entryPath)
		default:
			c.String(http.StatusBadRequest, "不支持在该类型文件中浏览内嵌文件")
			return
		}
		if readErr != nil {
			c.String(http.StatusInternalServerError, "读取压缩包内文件失败: %v", readErr)
			return
		}

		entryExt := strings.ToLower(filepath.Ext(entryPath))
		if isImageExt(entryExt) || isVideoExt(entryExt) {
			c.Data(http.StatusOK, mimeByExt(entryExt), data)
			return
		}

		var entryContent interface{}
		var entryType string
		entryLang := ""

		switch {
		case entryExt == ".md" || entryExt == ".markdown":
			html, err := services.RenderMarkdown(string(data))
			if err != nil {
				entryContent = string(data)
				entryType = "text"
			} else {
				entryContent = template.HTML(html)
				entryType = "markdown"
			}
		case entryExt == ".html" || entryExt == ".htm":
			c.Data(http.StatusOK, "text/html; charset=utf-8", data)
			return
		default:
			if codeLang, ok := services.CodeExtToLang[entryExt]; ok {
				entryContent = string(data)
				entryType = "code"
				entryLang = codeLang
			} else {
				entryContent = string(data)
				entryType = "text"
			}
		}

		entryDisplay := displayName + " › " + entryPath
		c.HTML(http.StatusOK, "fullpage.html", gin.H{
			"title":         entryDisplay,
			"content":       entryContent,
			"previewType":   entryType,
			"filename":      filename,
			"language":      entryLang,
			"parentArchive": filename,
				"showDownload":  ShowDownload,
			})
		return
	}

	var content interface{}
	var previewType string
	lang := ""

	switch ext {
	case ".md", ".markdown":
		mdContent, err := os.ReadFile(filePath)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取文件失败")
			return
		}
		htmlContent, err := services.RenderMarkdown(string(mdContent))
		if err != nil {
			c.String(http.StatusInternalServerError, "渲染 Markdown 失败: %v", err)
			return
		}
		content = template.HTML(htmlContent)
		previewType = "markdown"

	case ".docx":
		previewType = "docx"

	case ".pptx":
		previewType = "pptx"

	case ".xlsx", ".xls":
		html, err := services.ExcelToHTML(filePath)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取 Excel 失败: %v", err)
			return
		}
		content = template.HTML(html)
		previewType = "excel"

	case ".pdf":
		c.File(filePath)
		return

	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp", ".ico":
		c.File(filePath)
		return

	case ".mp4", ".webm", ".ogg", ".mov", ".avi", ".mkv":
		c.File(filePath)
		return

	case ".html", ".htm":
		c.File(filePath)
		return

	case ".zip", ".jar":
		html, err := services.ListZip(filePath, filename)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取压缩文件失败: %v", err)
			return
		}
		content = template.HTML(html)
		previewType = "archive"

	case ".tar", ".tar.gz", ".tgz":
		html, err := services.ListTar(filePath, filename)
		if err != nil {
			c.String(http.StatusInternalServerError, "读取压缩文件失败: %v", err)
			return
		}
		content = template.HTML(html)
		previewType = "archive"

	case ".gz":
		data, err := services.DecompressGzip(filePath)
		if err != nil {
			c.String(http.StatusInternalServerError, "解压 gzip 失败: %v", err)
			return
		}
		content = string(data)
		previewType = "text"

	default:
		if codeLang, ok := services.CodeExtToLang[ext]; ok {
			data, err := os.ReadFile(filePath)
			if err != nil {
				c.String(http.StatusInternalServerError, "读取文件失败")
				return
			}
			content = string(data)
			previewType = "code"
			lang = codeLang
		} else {
			data, err := os.ReadFile(filePath)
			if err != nil {
				c.String(http.StatusInternalServerError, "读取文件失败")
				return
			}
			content = string(data)
			previewType = "text"
		}
	}

	c.HTML(http.StatusOK, "fullpage.html", gin.H{
		"title":        displayName,
		"content":      content,
		"previewType":  previewType,
		"filename":     filename,
		"language":     lang,
		"showDownload": ShowDownload,
	})
}

// RawPreview 直接返回文件原始内容（用于 iframe 加载 HTML 等）
func RawPreview(c *gin.Context) {
	filename := c.Param("filename")
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}
	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}
	c.File(filePath)
}

// PreviewZipEntry 预览 zip/jar 压缩包内的单个文件
func PreviewZipEntry(c *gin.Context) {
	filename := c.Param("filename")
	zipPath := c.Query("path")

	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}
	if strings.Contains(zipPath, "..") || strings.HasPrefix(zipPath, "/") {
		c.String(http.StatusBadRequest, "非法的路径")
		return
	}
	if zipPath == "" {
		c.String(http.StatusBadRequest, "缺少 path 参数")
		return
	}

	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}

	data, err := services.ReadZipEntry(filePath, zipPath)
	if err != nil {
		c.String(http.StatusInternalServerError, "读取压缩包内文件失败: %v", err)
		return
	}

	entryPreview(c, filename, zipPath, data)
}

// PreviewTarEntry 预览 tar/tar.gz/tgz 压缩包内的单个文件
func PreviewTarEntry(c *gin.Context) {
	filename := c.Param("filename")
	entryPath := c.Query("path")

	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}
	if strings.Contains(entryPath, "..") || strings.HasPrefix(entryPath, "/") {
		c.String(http.StatusBadRequest, "非法的路径")
		return
	}
	if entryPath == "" {
		c.String(http.StatusBadRequest, "缺少 path 参数")
		return
	}

	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}

	data, err := services.ReadTarEntry(filePath, entryPath)
	if err != nil {
		c.String(http.StatusInternalServerError, "读取压缩包内文件失败: %v", err)
		return
	}

	entryPreview(c, filename, entryPath, data)
}

// entryPreview 渲染压缩包内单个文件的内容预览
func entryPreview(c *gin.Context, archiveFile, entryPath string, data []byte) {
	ext := strings.ToLower(filepath.Ext(entryPath))

	displayName := archiveFile
	if idx := strings.Index(archiveFile, "_"); idx > 0 {
		displayName = archiveFile[idx+1:]
	}
	displayName = displayName + " › " + entryPath

	if isImageExt(ext) || isVideoExt(ext) {
		c.Data(http.StatusOK, mimeByExt(ext), data)
		return
	}

	var content interface{}
	var previewType string
	lang := ""

	switch {
	case ext == ".md" || ext == ".markdown":
		html, err := services.RenderMarkdown(string(data))
		if err != nil {
			content = string(data)
			previewType = "text"
		} else {
			content = template.HTML(html)
			previewType = "markdown"
		}
	case ext == ".html" || ext == ".htm":
		content = template.HTML(fmt.Sprintf(
			"<div class=\"html-note\">⚠️ 压缩包内 HTML 已脱敏（纯文本）</div><pre><code>%s</code></pre>",
			template.HTMLEscapeString(string(data))))
		previewType = "markdown"
	default:
		if codeLang, ok := services.CodeExtToLang[ext]; ok {
			content = string(data)
			previewType = "code"
			lang = codeLang
		} else {
			content = string(data)
			previewType = "text"
		}
	}

	c.HTML(http.StatusOK, "preview.html", gin.H{
		"title":        displayName,
		"content":      content,
		"previewType":  previewType,
		"filename":     archiveFile,
		"language":     lang,
		"showDownload": ShowDownload,
	})
}

// PptxText 提取 PPTX 文本内容（用于浏览器渲染失败时的降级方案）
func PptxText(c *gin.Context) {
	filename := c.Param("filename")
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}

	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}

	text, err := services.ReadPPTX(filePath)
	if err != nil {
		c.String(http.StatusInternalServerError, "提取文本失败: %v", err)
		return
	}

	c.String(http.StatusOK, text)
}

// PptxHtml 提取 PPTX 文本并渲染为带颜色的 HTML
func PptxHtml(c *gin.Context) {
	filename := c.Param("filename")
	if strings.Contains(filename, "..") || strings.Contains(filename, "/") || strings.Contains(filename, "\\") {
		c.String(http.StatusBadRequest, "非法的文件名")
		return
	}

	filePath := filepath.Join("uploads", filename)
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.String(http.StatusNotFound, "文件不存在")
		return
	}

	html, err := services.RenderPPTXToHTML(filePath)
	if err != nil {
		c.String(http.StatusInternalServerError, "渲染 PPTX HTML 失败: %v", err)
		return
	}

	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, html)
}

// --- /open 相关 ---

// ViewURL 通用文件入口
//
//	GET  /open?url=<远程URL>              — 服务器下载远程文件
//	GET  /open?path=<本地路径>             — 读取服务器本地文件
//	POST /open (multipart file)           — 客户端上传文件
//	POST /open (base64=<data>&filename=)  — 客户端 base64 上传
func ViewURL(c *gin.Context) {
	if c.Request.Method == "POST" {
		viewURLUpload(c)
		return
	}

	target := c.Query("url")
	if target != "" {
		if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
			c.String(http.StatusBadRequest, "url 参数仅支持 http/https 协议，本地路径请用 path 参数")
			return
		}
		viewURLRemote(c, target)
		return
	}

	if path := c.Query("path"); path != "" {
		viewURLocal(c, path)
		return
	}

	c.String(http.StatusBadRequest, "缺少参数，远程文件用 url=，本地文件用 path=，上传文件用 POST")
}

// viewURLUpload 处理客户端上传（multipart file / base64）
func viewURLUpload(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 50<<20)

	var (
		data     []byte
		origName string
		err      error
	)

	// 优先取 base64 字段
	if b64 := c.PostForm("base64"); b64 != "" {
		data, err = base64.StdEncoding.DecodeString(b64)
		if err != nil {
			c.String(http.StatusBadRequest, "base64 解码失败: %v", err)
			return
		}
		origName = c.PostForm("filename")
		if origName == "" {
			origName = "upload.bin"
		}
	} else {
		// 回退到 multipart file 上传
		var fh *multipart.FileHeader
		fh, err = c.FormFile("file")
		if err != nil {
			c.String(http.StatusBadRequest, "上传失败，请提供 file 字段或 base64+filename 字段: %v", err)
			return
		}
		origName = fh.Filename
		var src multipart.File
		src, err = fh.Open()
		if err != nil {
			c.String(http.StatusInternalServerError, "读取上传文件失败: %v", err)
			return
		}
		data, err = io.ReadAll(src)
		src.Close()
		if err != nil {
			c.String(http.StatusInternalServerError, "读取上传文件失败: %v", err)
			return
		}
	}

	// 扩展名校验
	archiveExt := services.GetArchiveExt(origName)
	ext := archiveExt
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(origName))
	}
	if ext != "" && !isAllowedExt(ext) {
		c.String(http.StatusBadRequest, "不支持的文件格式: %s", ext)
		return
	}

	// 内容哈希去重
	hash := sha256.Sum256(data)
	hashStr := fmt.Sprintf("%x", hash)[:16]
	safeName := fmt.Sprintf("cache_%s_%s", hashStr, origName)
	safeName = strings.ReplaceAll(safeName, "..", "")
	safeName = strings.ReplaceAll(safeName, "/", "")
	safeName = strings.ReplaceAll(safeName, "\\", "")

	dstPath := filepath.Join("uploads", safeName)
	if _, err := os.Stat(dstPath); err == nil {
		c.Redirect(http.StatusFound, "/view/"+safeName)
		return
	}

	if err := os.WriteFile(dstPath, data, 0644); err != nil {
		c.String(http.StatusInternalServerError, "保存文件失败: %v", err)
		return
	}
	c.Redirect(http.StatusFound, "/view/"+safeName)
}

// viewURLocal 处理本地文件路径预览
func viewURLocal(c *gin.Context, path string) {
	clean := filepath.Clean(path)
	if strings.Contains(clean, "..") {
		c.String(http.StatusBadRequest, "非法的路径")
		return
	}

	info, err := os.Stat(clean)
	if err != nil {
		c.String(http.StatusNotFound, "文件不存在: %v", err)
		return
	}
	if info.IsDir() {
		c.String(http.StatusBadRequest, "不支持目录预览")
		return
	}
	if info.Size() > 50<<20 {
		c.String(http.StatusBadRequest, "文件超过 50MB 限制")
		return
	}

	origName := filepath.Base(clean)
	if origName == "" {
		origName = "file"
	}

	archiveExt := services.GetArchiveExt(origName)
	ext := archiveExt
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(origName))
	}
	if ext != "" && !isAllowedExt(ext) {
		c.String(http.StatusBadRequest, "不支持的文件格式: %s", ext)
		return
	}

	absPath, _ := filepath.Abs(clean)
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(absPath)))[:16]
	safeName := fmt.Sprintf("cache_%s_%s", hash, origName)
	safeName = strings.ReplaceAll(safeName, "..", "")
	safeName = strings.ReplaceAll(safeName, "/", "")
	safeName = strings.ReplaceAll(safeName, "\\", "")

	dstPath := filepath.Join("uploads", safeName)

	if _, err := os.Stat(dstPath); err == nil {
		c.Redirect(http.StatusFound, "/view/"+safeName)
		return
	}

	src, err := os.Open(clean)
	if err != nil {
		c.String(http.StatusInternalServerError, "读取文件失败: %v", err)
		return
	}
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		c.String(http.StatusInternalServerError, "缓存失败: %v", err)
		return
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		os.Remove(dstPath)
		c.String(http.StatusInternalServerError, "缓存失败: %v", err)
		return
	}

	c.Redirect(http.StatusFound, "/view/"+safeName)
}

// viewURLRemote 处理远程 URL 下载预览
func viewURLRemote(c *gin.Context, targetURL string) {
	urlPath := targetURL
	if qidx := strings.IndexByte(urlPath, '?'); qidx >= 0 {
		urlPath = urlPath[:qidx]
	}
	origName := urlPath
	if idx := strings.LastIndexByte(urlPath, '/'); idx >= 0 {
		origName = urlPath[idx+1:]
	}
	if origName == "" {
		origName = "download"
	}

	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(targetURL)))[:16]
	safeName := fmt.Sprintf("cache_%s_%s", hash, origName)
	safeName = strings.ReplaceAll(safeName, "..", "")
	safeName = strings.ReplaceAll(safeName, "/", "")
	safeName = strings.ReplaceAll(safeName, "\\", "")

	dstPath := filepath.Join("uploads", safeName)

	if _, err := os.Stat(dstPath); err == nil {
		c.Redirect(http.StatusFound, "/view/"+safeName)
		return
	}

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Get(targetURL)
	if err != nil {
		c.String(http.StatusBadGateway, "下载失败: %v", err)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		c.String(http.StatusBadGateway, "远端返回状态码 %d", resp.StatusCode)
		return
	}

	archiveExt := services.GetArchiveExt(origName)
	ext := archiveExt
	if ext == "" {
		ext = strings.ToLower(filepath.Ext(origName))
	}
	if ext == "" {
		ct := resp.Header.Get("Content-Type")
		switch {
		case strings.HasPrefix(ct, "image/jpeg"):
			ext = ".jpg"
		case strings.HasPrefix(ct, "image/png"):
			ext = ".png"
		case strings.HasPrefix(ct, "image/gif"):
			ext = ".gif"
		case strings.HasPrefix(ct, "image/webp"):
			ext = ".webp"
		case strings.HasPrefix(ct, "image/svg"):
			ext = ".svg"
		case strings.HasPrefix(ct, "image/"):
			ext = ".jpg"
		case strings.HasPrefix(ct, "video/"):
			ext = ".mp4"
		case strings.HasPrefix(ct, "text/html"):
			ext = ".html"
		case strings.HasPrefix(ct, "text/plain"):
			ext = ".txt"
		case strings.HasPrefix(ct, "application/pdf"):
			ext = ".pdf"
		case strings.HasPrefix(ct, "application/zip"):
			ext = ".zip"
		case strings.HasPrefix(ct, "application/vnd.openxmlformats-officedocument.spreadsheetml"):
			ext = ".xlsx"
		case strings.HasPrefix(ct, "application/vnd.openxmlformats-officedocument.presentationml"):
			ext = ".pptx"
		case strings.HasPrefix(ct, "application/vnd.openxmlformats-officedocument.wordprocessingml"):
			ext = ".docx"
		}
		if ext != "" {
			safeName = safeName + ext
			dstPath = filepath.Join("uploads", safeName)
		}
	}

	if ext != "" && !isAllowedExt(ext) {
		c.String(http.StatusBadRequest, "不支持的文件格式: %s", ext)
		return
	}

	out, err := os.Create(dstPath)
	if err != nil {
		c.String(http.StatusInternalServerError, "保存文件失败: %v", err)
		return
	}
	defer out.Close()

	limited := io.LimitReader(resp.Body, 50<<20)
	written, err := io.Copy(out, limited)
	if err != nil {
		os.Remove(dstPath)
		c.String(http.StatusInternalServerError, "下载中断: %v", err)
		return
	}
	if written >= 50<<20 {
		os.Remove(dstPath)
		c.String(http.StatusBadRequest, "文件超过 50MB 限制")
		return
	}

	c.Redirect(http.StatusFound, "/view/"+safeName)
}

// --- 辅助函数 ---

func isAllowedExt(ext string) bool {
	baseExts := map[string]bool{
		".md": true, ".markdown": true,
		".docx": true, ".pptx": true,
		".xlsx": true, ".xls": true,
		".pdf": true,
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
		".webp": true, ".svg": true, ".bmp": true, ".ico": true,
		".mp4": true, ".webm": true, ".ogg": true, ".mov": true,
		".avi": true, ".mkv": true,
		".zip": true, ".jar": true,
		".tar": true, ".tar.gz": true, ".tgz": true, ".gz": true,
		".txt": true, ".csv": true, ".log": true,
		".html": true, ".htm": true,
	}
	if baseExts[ext] {
		return true
	}
	_, ok := services.CodeExtToLang[ext]
	return ok
}

func isImageExt(ext string) bool {
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return true
	}
	return false
}

func isVideoExt(ext string) bool {
	switch ext {
	case ".mp4", ".webm", ".ogg", ".mov", ".avi", ".mkv":
		return true
	}
	return false
}

func mimeByExt(ext string) string {
	switch ext {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".svg":
		return "image/svg+xml"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".ogg":
		return "video/ogg"
	case ".mov":
		return "video/quicktime"
	case ".avi":
		return "video/x-msvideo"
	case ".mkv":
		return "video/x-matroska"
	default:
		return "application/octet-stream"
	}
}
