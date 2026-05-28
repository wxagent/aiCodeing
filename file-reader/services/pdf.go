package services

import (
	"fmt"
	"strings"

	"github.com/ledongthuc/pdf"
)

// ReadPDF 从 PDF 文件中提取文本内容
func ReadPDF(path string) (string, error) {
	f, r, err := pdf.Open(path)
	if err != nil {
		return "", fmt.Errorf("打开 PDF 文件失败: %w", err)
	}
	defer f.Close()

	totalPage := r.NumPage()

	var textParts []string
	maxPages := 200
	if totalPage < maxPages {
		maxPages = totalPage
	}

	for pageNum := 1; pageNum <= maxPages; pageNum++ {
		p := r.Page(pageNum)
		if p.V.IsNull() {
			continue
		}

		rows, err := p.GetTextByRow()
		if err != nil {
			continue
		}

		var pageLines []string
		for _, row := range rows {
			var rowText string
			for _, word := range row.Content {
				rowText += word.S
			}
			rowText = strings.TrimSpace(rowText)
			if rowText != "" {
				pageLines = append(pageLines, rowText)
			}
		}

		if len(pageLines) > 0 {
			textParts = append(textParts,
				fmt.Sprintf("------ 第 %d 页 / 共 %d 页 ------", pageNum, totalPage))
			textParts = append(textParts, pageLines...)
			textParts = append(textParts, "")
		}
	}

	if len(textParts) == 0 {
		return "（PDF 文件无可提取的文本内容，可能为扫描件或图片型 PDF）", nil
	}

	if totalPage > maxPages {
		textParts = append(textParts,
			fmt.Sprintf("... (文件共 %d 页，仅展示前 %d 页)", totalPage, maxPages))
	}

	return strings.Join(textParts, "\n"), nil
}
