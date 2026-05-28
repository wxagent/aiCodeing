package services

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// wxBody 表示 word/document.xml 中的 body 结构
type wxBody struct {
	XMLName xml.Name      `xml:"http://schemas.openxmlformats.org/wordprocessingml/2006/main body"`
	Paras   []wxParagraph `xml:"p"`
}

type wxParagraph struct {
	XMLName xml.Name `xml:"http://schemas.openxmlformats.org/wordprocessingml/2006/main p"`
	Runs    []wxRun  `xml:"r"`
}

type wxRun struct {
	XMLName xml.Name `xml:"http://schemas.openxmlformats.org/wordprocessingml/2006/main r"`
	Texts   []wxText `xml:"t"`
}

type wxText struct {
	XMLName       xml.Name `xml:"http://schemas.openxmlformats.org/wordprocessingml/2006/main t"`
	Text          string   `xml:",chardata"`
	PreserveSpace *string  `xml:"space,attr"`
}

// ReadDocx 从 docx 文件中提取纯文本内容
func ReadDocx(path string) (string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("打开 docx 文件失败: %w", err)
	}
	defer r.Close()

	// 查找 word/document.xml
	var documentXML []byte
	for _, f := range r.File {
		if f.Name == "word/document.xml" {
			rc, err := f.Open()
			if err != nil {
				return "", fmt.Errorf("读取 document.xml 失败: %w", err)
			}
			documentXML, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return "", fmt.Errorf("读取 document.xml 内容失败: %w", err)
			}
			break
		}
	}

	if documentXML == nil {
		return "", fmt.Errorf("未找到 word/document.xml")
	}

	return extractDocxText(string(documentXML))
}

// extractDocxText 解析 docx XML 并提取纯文本
func extractDocxText(xmlContent string) (string, error) {
	var body wxBody
	if err := xml.Unmarshal([]byte(xmlContent), &body); err != nil {
		// 回退方案：直接剥离 XML 标签提取文本
		decoder := xml.NewDecoder(strings.NewReader(xmlContent))
		var textParts []string
		for {
			token, err := decoder.Token()
			if err != nil {
				break
			}
			switch t := token.(type) {
			case xml.CharData:
				text := strings.TrimSpace(string(t))
				if text != "" {
					textParts = append(textParts, text)
				}
			}
		}
		if len(textParts) > 0 {
			return strings.Join(textParts, "\n"), nil
		}
		return "", fmt.Errorf("解析 docx XML 失败: %w", err)
	}

	var lines []string
	for _, para := range body.Paras {
		var lineParts []string
		for _, run := range para.Runs {
			for _, t := range run.Texts {
				lineParts = append(lineParts, t.Text)
			}
		}
		line := strings.TrimSpace(strings.Join(lineParts, ""))
		if line != "" {
			lines = append(lines, line)
		}
	}

	if len(lines) == 0 {
		return "(文档内容为空)", nil
	}
	return strings.Join(lines, "\n"), nil
}
