package services

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"
)

// archiveEntry 压缩包内的条目信息
type archiveEntry struct {
	Name     string
	IsDir    bool
	Size     int64
	CompSize int64
}

// ListZip 读取 zip/jar 文件并返回可点击的目录树 HTML
func ListZip(path, outerFilename string) (string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("打开压缩文件失败: %w", err)
	}
	defer r.Close()

	var entries []archiveEntry
	for _, f := range r.File {
		entries = append(entries, archiveEntry{
			Name:     f.Name,
			IsDir:    f.FileInfo().IsDir(),
			Size:     int64(f.UncompressedSize64),
			CompSize: int64(f.CompressedSize64),
		})
	}

	return buildArchiveHTML(entries, outerFilename, "/view/")
}

// ListTar 读取 tar/tar.gz/tgz 文件并返回可点击的目录树 HTML
func ListTar(path, outerFilename string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	var reader io.Reader = f
	name := strings.ToLower(path)
	if strings.HasSuffix(name, ".gz") || strings.HasSuffix(name, ".tgz") {
		gzr, err := gzip.NewReader(f)
		if err != nil {
			return "", fmt.Errorf("解压 gzip 失败: %w", err)
		}
		defer gzr.Close()
		reader = gzr
	}

	tr := tar.NewReader(reader)
	var entries []archiveEntry

	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("读取 tar 条目失败: %w", err)
		}
		name := header.Name
		name = strings.TrimSuffix(name, "/")
		entries = append(entries, archiveEntry{
			Name:  name,
			IsDir: header.FileInfo().IsDir(),
			Size:  header.Size,
		})
	}

	return buildArchiveHTML(entries, outerFilename, "/view/")
}

// ReadZipEntry 从 zip 文件中读取指定路径的文件内容
func ReadZipEntry(zipPath, entryPath string) ([]byte, error) {
	if strings.Contains(entryPath, "..") {
		return nil, fmt.Errorf("非法的路径: %s", entryPath)
	}
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("打开压缩文件失败: %w", err)
	}
	defer r.Close()
	for _, f := range r.File {
		if f.Name == entryPath && !f.FileInfo().IsDir() {
			rc, err := f.Open()
			if err != nil {
				return nil, fmt.Errorf("读取条目失败: %w", err)
			}
			defer rc.Close()
			return io.ReadAll(rc)
		}
	}
	return nil, fmt.Errorf("未找到文件: %s", entryPath)
}

// ReadTarEntry 从 tar/tar.gz/tgz 文件中读取指定路径的文件内容
func ReadTarEntry(tarPath, entryPath string) ([]byte, error) {
	if strings.Contains(entryPath, "..") {
		return nil, fmt.Errorf("非法的路径: %s", entryPath)
	}
	f, err := os.Open(tarPath)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()

	var reader io.Reader = f
	name := strings.ToLower(tarPath)
	if strings.HasSuffix(name, ".gz") || strings.HasSuffix(name, ".tgz") {
		gzr, err := gzip.NewReader(f)
		if err != nil {
			return nil, fmt.Errorf("解压 gzip 失败: %w", err)
		}
		defer gzr.Close()
		reader = gzr
	}

	tr := tar.NewReader(reader)
	for {
		header, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("读取 tar 条目失败: %w", err)
		}
		hName := strings.TrimSuffix(header.Name, "/")
		if hName == entryPath && !header.FileInfo().IsDir() {
			return io.ReadAll(tr)
		}
	}
	return nil, fmt.Errorf("未找到文件: %s", entryPath)
}

// DecompressGzip 解压 .gz 单文件并返回原始内容
func DecompressGzip(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %w", err)
	}
	defer f.Close()
	gzr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("解压 gzip 失败: %w", err)
	}
	defer gzr.Close()
	return io.ReadAll(gzr)
}

// GetArchiveExt 识别复合扩展名（如 .tar.gz → .tar.gz, .tgz → .tgz）
func GetArchiveExt(filename string) string {
	lower := strings.ToLower(filename)
	if strings.HasSuffix(lower, ".tar.gz") {
		return ".tar.gz"
	}
	if strings.HasSuffix(lower, ".tgz") {
		return ".tgz"
	}
	return ""
}

// buildArchiveHTML 构建压缩包目录树 HTML（同时用于 zip / tar）
func buildArchiveHTML(entries []archiveEntry, outerFilename, previewRoute string) (string, error) {
	if len(entries) == 0 {
		return "<p>（空压缩包）</p>", nil
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	var totalUncompressed int64
	var fileCount int
	for _, e := range entries {
		if !e.IsDir {
			totalUncompressed += e.Size
			fileCount++
		}
	}

	// 可预览的文件扩展名
	previewableExt := map[string]bool{
		".md": true, ".markdown": true,
		".txt": true, ".csv": true, ".log": true,
		".html": true, ".htm": true,
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
		".webp": true, ".svg": true, ".bmp": true, ".ico": true,
		".mp4": true, ".webm": true, ".ogg": true, ".mov": true,
	}
	for ext := range CodeExtToLang {
		previewableExt[ext] = true
	}

	type treeNode struct {
		name     string
		fullPath string
		isDir    bool
		size     int64
		compSize int64
		children []*treeNode
	}

	rootMap := make(map[string]*treeNode)
	allPaths := make(map[string]bool)

	for _, e := range entries {
		parts := strings.Split(e.Name, "/")
		for i := 1; i <= len(parts); i++ {
			p := strings.Join(parts[:i], "/")
			if !allPaths[p] {
				allPaths[p] = true
				isDir := i < len(parts) || e.IsDir
				node := &treeNode{name: parts[i-1], fullPath: p, isDir: isDir}
				if !isDir {
					node.size = e.Size
					node.compSize = e.CompSize
				}
				rootMap[p] = node
			}
		}
	}

	var roots []*treeNode
	for path, node := range rootMap {
		if idx := strings.LastIndex(path, "/"); idx >= 0 {
			parentPath := path[:idx]
			if parent, ok := rootMap[parentPath]; ok {
				parent.children = append(parent.children, node)
			}
		} else {
			roots = append(roots, node)
		}
	}

	var sortNodes func(nodes []*treeNode)
	sortNodes = func(nodes []*treeNode) {
		sort.Slice(nodes, func(i, j int) bool {
			if nodes[i].isDir != nodes[j].isDir {
				return nodes[i].isDir
			}
			return strings.ToLower(nodes[i].name) < strings.ToLower(nodes[j].name)
		})
		for _, n := range nodes {
			sortNodes(n.children)
		}
	}
	sortNodes(roots)

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("<div class=\"archive-meta\">📦 共 %d 个文件 / 解压后 %s</div>\n",
		fileCount, formatArchiveSize(totalUncompressed)))
	sb.WriteString("<ul class=\"archive-tree\">\n")

	var renderTree func(nodes []*treeNode, depth int)
	renderTree = func(nodes []*treeNode, depth int) {
		for _, node := range nodes {
			padding := depth * 20
			if node.isDir {
				sb.WriteString(fmt.Sprintf("<li class=\"archive-dir\" style=\"padding-left:%dpx\">📁 %s</li>\n",
					padding, html.EscapeString(node.name)))
				renderTree(node.children, depth+1)
			} else {
				sizeStr := formatArchiveSize(node.size)
				var ratioStr string
				if node.size > 0 && node.compSize > 0 {
					ratio := float64(node.compSize) / float64(node.size) * 100
					ratioStr = fmt.Sprintf(" <span class=\"archive-ratio\">(%.0f%%)</span>", ratio)
				}

				ext := ""
				if idx := strings.LastIndex(node.name, "."); idx >= 0 {
					ext = strings.ToLower(node.name[idx:])
				}

				if previewableExt[ext] {
					href := fmt.Sprintf("%s%s?path=%s",
						previewRoute,
						url.PathEscape(outerFilename),
						url.QueryEscape(node.fullPath))
					sb.WriteString(fmt.Sprintf(
						"<li class=\"archive-file\" style=\"padding-left:%dpx\">"+
							"<a href=\"%s\" class=\"archive-link\">📄 %s</a>"+
							" <span class=\"archive-size\">%s</span>%s</li>\n",
						padding, href, html.EscapeString(node.name), sizeStr, ratioStr))
				} else {
					sb.WriteString(fmt.Sprintf(
						"<li class=\"archive-file\" style=\"padding-left:%dpx\">📄 %s <span class=\"archive-size\">%s</span>%s</li>\n",
						padding, html.EscapeString(node.name), sizeStr, ratioStr))
				}
			}
		}
	}
	renderTree(roots, 0)

	sb.WriteString("</ul>\n")
	return sb.String(), nil
}

func formatArchiveSize(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	} else if size < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(size)/1024)
	} else if size < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(size)/(1024*1024))
	}
	return fmt.Sprintf("%.1f GB", float64(size)/(1024*1024*1024))
}
