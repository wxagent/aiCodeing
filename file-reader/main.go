package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filepreview/handlers"

	"github.com/gin-gonic/gin"
)

// Config 应用配置
type Config struct {
	Routes       []string `json:"routes"`         // 启用的路由组，["all"] 表示全部
	Port         string   `json:"port"`           // 监听端口，如 ":8014"
	CacheTTL     int      `json:"cache_ttl"`      // 缓存文件保留时间（分钟），默认 60
	CacheMaxSize int      `json:"cache_max_size"` // 缓存目录最大磁盘占用（MB），默认 500
	ShowDownload bool     `json:"show_download"`  // 预览页是否显示下载按钮
}

// loadConfig 加载配置文件，文件不存在时返回默认配置
func loadConfig(path string) *Config {
	cfg := &Config{}
	f, err := os.Open(path)
	if err != nil {
		log.Printf("未找到配置文件 %s，使用默认配置", path)
		return nil
	}
	defer f.Close()
	if err := json.NewDecoder(f).Decode(cfg); err != nil {
		log.Printf("配置文件 %s 格式错误: %v，使用默认配置", path, err)
		return nil
	}
	return cfg
}

func main() {
	cfg := loadConfig("config.json")

	uploadsDir := filepath.Join(".", "uploads")
	if err := os.MkdirAll(uploadsDir, 0755); err != nil {
		log.Fatalf("创建上传目录失败: %v", err)
	}

	cssDir := filepath.Join(".", "static", "css")
	if err := os.MkdirAll(cssDir, 0755); err != nil {
		log.Fatalf("创建静态资源目录失败: %v", err)
	}

	tmplDir := filepath.Join(".", "templates")
	if err := os.MkdirAll(tmplDir, 0755); err != nil {
		log.Fatalf("创建模板目录失败: %v", err)
	}

	r := gin.Default()
	r.LoadHTMLGlob("templates/*")

	// 静态资源始终挂载
	r.Static("/static", "./static")

	if routesEnabled(cfg, "index") {
		r.GET("/", handlers.Index)
	}
	if routesEnabled(cfg, "upload") {
		r.POST("/upload", handlers.Upload)
	}
	if routesEnabled(cfg, "static") {
		r.Static("/uploads", "./uploads")
	}
	if routesEnabled(cfg, "preview") {
		r.GET("/preview/:filename", handlers.Preview)
	}
	if routesEnabled(cfg, "view") {
		r.GET("/view/:filename", handlers.FullPreview)
		r.GET("/preview-zip/:filename", handlers.PreviewZipEntry)
		r.GET("/preview-tar/:filename", handlers.PreviewTarEntry)
		r.GET("/raw/:filename", handlers.RawPreview)
	}
	if routesEnabled(cfg, "api") {
		r.GET("/api/pptx-text/:filename", handlers.PptxText)
		r.GET("/api/pptx-html/:filename", handlers.PptxHtml)
	}
	if routesEnabled(cfg, "open") {
		r.GET("/open", handlers.ViewURL)
		r.POST("/open", handlers.ViewURL)
	}

	// 下载按钮开关
	if cfg != nil {
		handlers.ShowDownload = cfg.ShowDownload
	}

	// 启动后台缓存清理
	cacheTTL := 60
	cacheMaxSize := 500
	if cfg != nil {
		if cfg.CacheTTL > 0 {
			cacheTTL = cfg.CacheTTL
		}
		if cfg.CacheMaxSize > 0 {
			cacheMaxSize = cfg.CacheMaxSize
		}
	}
	startCacheCleaner(uploadsDir, time.Duration(cacheTTL)*time.Minute, int64(cacheMaxSize)*1024*1024)

	addr := ":8014"
	if cfg != nil && cfg.Port != "" {
		addr = cfg.Port
	}
	if envPort := os.Getenv("PORT"); envPort != "" {
		addr = ":" + envPort
	}

	log.Printf("文件预览服务启动 -> http://localhost%s", addr)
	if err := r.Run(addr); err != nil {
		log.Fatalf("服务启动失败: %v", err)
	}
}

func routesEnabled(cfg *Config, name string) bool {
	if val := os.Getenv("ROUTES"); val != "" {
		if val == "all" {
			return true
		}
		for _, s := range strings.Split(val, ",") {
			if strings.TrimSpace(s) == name {
				return true
			}
		}
		return false
	}

	if cfg != nil && len(cfg.Routes) > 0 {
		for _, r := range cfg.Routes {
			if r == "all" {
				return true
			}
			if r == name {
				return true
			}
		}
		return false
	}

	return true
}

// startCacheCleaner 启动后台缓存清理协程
func startCacheCleaner(dir string, ttl time.Duration, maxSize int64) {
	go func() {
		interval := ttl / 2
		if interval < time.Minute {
			interval = time.Minute
		}
		for {
			time.Sleep(interval)
			now := time.Now()
			var totalSize int64

			entries, err := os.ReadDir(dir)
			if err != nil {
				continue
			}

			for _, entry := range entries {
				if entry.IsDir() {
					continue
				}
				if !strings.HasPrefix(entry.Name(), "cache_") {
					continue
				}

				info, err := entry.Info()
				if err != nil {
					continue
				}

				totalSize += info.Size()

				// 按 TTL 淘汰
				if now.Sub(info.ModTime()) > ttl {
					os.Remove(filepath.Join(dir, entry.Name()))
					log.Printf("缓存淘汰: %s（超过 TTL）", entry.Name())
				}
			}

			// 按总大小淘汰（超过 maxSize 时删除最旧的文件）
			if totalSize > maxSize {
				// 重新读取，按修改时间排序
				entries, _ = os.ReadDir(dir)
				var oldFiles []struct {
					name string
					mod  time.Time
					size int64
				}
				for _, entry := range entries {
					if entry.IsDir() || !strings.HasPrefix(entry.Name(), "cache_") {
						continue
					}
					info, _ := entry.Info()
					if info != nil {
						oldFiles = append(oldFiles, struct {
							name string
							mod  time.Time
							size int64
						}{entry.Name(), info.ModTime(), info.Size()})
					}
				}
				// 按修改时间升序（最旧在前）
				for i := 0; i < len(oldFiles); i++ {
					for j := i + 1; j < len(oldFiles); j++ {
						if oldFiles[j].mod.Before(oldFiles[i].mod) {
							oldFiles[i], oldFiles[j] = oldFiles[j], oldFiles[i]
						}
					}
				}
				for _, f := range oldFiles {
					if totalSize <= maxSize {
						break
					}
					os.Remove(filepath.Join(dir, f.name))
					totalSize -= f.size
					log.Printf("缓存淘汰: %s（超过空间上限）", f.name)
				}
			}
		}
	}()
}
