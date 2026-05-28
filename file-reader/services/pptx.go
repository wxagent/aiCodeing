package services

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
)

// ReadPPTX 从 pptx 文件中提取所有幻灯片的纯文本内容
func ReadPPTX(path string) (string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("打开 pptx 文件失败: %w", err)
	}
	defer r.Close()

	var slideFiles []string
	for _, f := range r.File {
		name := f.Name
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			slideFiles = append(slideFiles, name)
		}
	}
	if len(slideFiles) == 0 {
		return "", fmt.Errorf("未找到幻灯片内容")
	}

	sort.Slice(slideFiles, func(i, j int) bool {
		return slideFiles[i] < slideFiles[j]
	})

	var sections []string
	for _, slidePath := range slideFiles {
		slideXML := readZipEntry(r, slidePath)
		if slideXML == nil {
			continue
		}
		text := extractPPTXText(string(slideXML))
		text = strings.TrimSpace(text)
		if text != "" {
			slideNum := extractSlideNumber(slidePath)
			sections = append(sections, fmt.Sprintf("--- 幻灯片 %d ---\n%s", slideNum, text))
		}
	}
	if len(sections) == 0 {
		return "（PPTX 文件中未提取到文本内容）", nil
	}
	return strings.Join(sections, "\n\n"), nil
}

// RenderPPTXToHTML 从 pptx 文件中提取文本并渲染为带颜色的 HTML
func RenderPPTXToHTML(path string) (string, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return "", fmt.Errorf("打开 pptx 文件失败: %w", err)
	}
	defer r.Close()

	themeColors := parseThemeColors(r)

	var slideFiles []string
	for _, f := range r.File {
		name := f.Name
		if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
			slideFiles = append(slideFiles, name)
		}
	}
	if len(slideFiles) == 0 {
		return "", fmt.Errorf("未找到幻灯片内容")
	}

	sort.Slice(slideFiles, func(i, j int) bool {
		return slideFiles[i] < slideFiles[j]
	})

	var slides []string
	for _, slidePath := range slideFiles {
		slideXML := readZipEntry(r, slidePath)
		if slideXML == nil {
			continue
		}
		html := renderSlideHTML(string(slideXML), themeColors)
		html = strings.TrimSpace(html)
		if html != "" {
			slideNum := extractSlideNumber(slidePath)
			slides = append(slides, fmt.Sprintf(
				`<div class="pptx-slide"><h3 class="pptx-slide-title">幻灯片 %d</h3>%s</div>`,
				slideNum, html))
		}
	}
	if len(slides) == 0 {
		return "<p>（PPTX 文件中未提取到文本内容）</p>", nil
	}
	return strings.Join(slides, "\n"), nil
}

// ---------------------------------------------------------------------------
// XML 类型定义
// ---------------------------------------------------------------------------

type pptxSrgbClr struct {
	Val string `xml:"val,attr"`
}

type pptxSchemeClr struct {
	Val string `xml:"val,attr"`
}

type pptxSolidFill struct {
	Srgb   *pptxSrgbClr   `xml:"srgbClr"`
	Scheme *pptxSchemeClr `xml:"schemeClr"`
}

type pptxRPr struct {
	Sz        int            `xml:"sz,attr"`
	B         int            `xml:"b,attr"`
	SolidFill *pptxSolidFill `xml:"solidFill"`
}

type pptxRElement struct {
	RPr *pptxRPr `xml:"rPr"`
	T   string   `xml:"t"`
}

type pptxPElement struct {
	R   []pptxRElement `xml:"r"`
	PPr *struct {
		DefRPr    *pptxRPr        `xml:"defRPr"`
		SolidFill *pptxSolidFill  `xml:"solidFill"`
	} `xml:"pPr"`
}

type pptxTxBody struct {
	P []pptxPElement `xml:"p"`
}

type pptxSpElement struct {
	TxBody *pptxTxBody `xml:"txBody"`
}

type pptxSpTree struct {
	Sp []pptxSpElement `xml:"sp"`
}

type pptxCSld struct {
	SpTree *pptxSpTree `xml:"spTree"`
}

type pptxSlide struct {
	CSld *pptxCSld `xml:"cSld"`
}

// ---------------------------------------------------------------------------
// 主题色解析
// ---------------------------------------------------------------------------

type pptxThemeColors struct {
	Values map[string]string
}

func parseThemeColors(r *zip.ReadCloser) *pptxThemeColors {
	tc := &pptxThemeColors{Values: map[string]string{
		"dk1": "000000", "lt1": "FFFFFF",
		"dk2": "44546A", "lt2": "E7E6E6",
		"accent1": "4472C4", "accent2": "ED7D31",
		"accent3": "A5A5A5", "accent4": "FFC000",
		"accent5": "5B9BD5", "accent6": "70AD47",
		"hlink": "0563C1", "folHlink": "954F72",
		"tx1": "000000", "tx2": "44546A",
		"bg1": "FFFFFF", "bg2": "E7E6E6",
	}}

	themeXML := readZipEntry(r, "ppt/theme/theme1.xml")
	if themeXML == nil {
		return tc
	}

	type schemeClrElement struct {
		XMLName xml.Name
		Srgb    *pptxSrgbClr `xml:"srgbClr"`
		SysClr  *struct {
			LastClr string `xml:"lastClr,attr"`
		} `xml:"sysClr"`
	}
	type clrScheme struct {
		Name string             `xml:"name,attr"`
		Els  []schemeClrElement `xml:",any"`
	}
	type themeElements struct {
		ClrScheme *clrScheme `xml:"clrScheme"`
	}
	type theme struct {
		Els *themeElements `xml:"themeElements"`
	}

	var t theme
	if err := xml.Unmarshal(themeXML, &t); err != nil {
		return tc
	}
	if t.Els == nil || t.Els.ClrScheme == nil {
		return tc
	}

	for _, el := range t.Els.ClrScheme.Els {
		key := el.XMLName.Local
		if el.Srgb != nil {
			tc.Values[key] = el.Srgb.Val
		} else if el.SysClr != nil && el.SysClr.LastClr != "" {
			tc.Values[key] = el.SysClr.LastClr
		}
	}
	return tc
}

// ---------------------------------------------------------------------------
// 幻灯片渲染
// ---------------------------------------------------------------------------

func renderSlideHTML(xmlContent string, theme *pptxThemeColors) string {
	var s pptxSlide
	if err := xml.Unmarshal([]byte(xmlContent), &s); err != nil {
		return ""
	}
	if s.CSld == nil || s.CSld.SpTree == nil {
		return ""
	}

	var paragraphs []string
	for _, sp := range s.CSld.SpTree.Sp {
		if sp.TxBody == nil {
			continue
		}
		for _, p := range sp.TxBody.P {
			var parts []string
			// 段落级默认颜色（defRPr），当 run 没有 rPr 时使用
			var defColor string
			if p.PPr != nil && p.PPr.DefRPr != nil {
				defColor = resolveRunColor(p.PPr.DefRPr, theme)
			}
			for _, r := range p.R {
				text := strings.TrimSpace(r.T)
				if text == "" {
					continue
				}
				color := resolveRunColor(r.RPr, theme)
				if color == "" && r.RPr == nil {
					color = defColor
				}
				escaped := templateEscape(text)
				if color != "" {
					parts = append(parts, fmt.Sprintf(`<span style="color:#%s">%s</span>`, color, escaped))
				} else {
					parts = append(parts, escaped)
				}
			}
			if len(parts) > 0 {
				paragraphs = append(paragraphs, "<p>"+strings.Join(parts, "")+"</p>")
			}
		}
	}
	return strings.Join(paragraphs, "\n")
}

func resolveRunColor(rPr *pptxRPr, theme *pptxThemeColors) string {
	if rPr == nil || rPr.SolidFill == nil {
		return ""
	}
	if rPr.SolidFill.Srgb != nil {
		return rPr.SolidFill.Srgb.Val
	}
	if rPr.SolidFill.Scheme != nil {
		if c, ok := theme.Values[rPr.SolidFill.Scheme.Val]; ok {
			return c
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// 通用辅助
// ---------------------------------------------------------------------------

func templateEscape(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, `"`, "&quot;")
	s = strings.ReplaceAll(s, "'", "&#39;")
	return s
}

func readZipEntry(r *zip.ReadCloser, path string) []byte {
	for _, f := range r.File {
		if f.Name == path {
			rc, err := f.Open()
			if err != nil {
				return nil
			}
			defer rc.Close()
			data, err := io.ReadAll(rc)
			if err != nil {
				return nil
			}
			return data
		}
	}
	return nil
}

func extractPPTXText(xmlContent string) string {
	d := xml.NewDecoder(strings.NewReader(xmlContent))
	var words []string
	inT := false
	for {
		token, err := d.Token()
		if err != nil {
			break
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				inT = true
			}
		case xml.EndElement:
			if t.Name.Local == "t" {
				inT = false
			}
		case xml.CharData:
			if inT {
				text := strings.TrimSpace(string(t))
				if text != "" {
					words = append(words, text)
				}
			}
		}
	}
	return strings.Join(words, " ")
}

func extractSlideNumber(path string) int {
	base := strings.TrimPrefix(path, "ppt/slides/slide")
	base = strings.TrimSuffix(base, ".xml")
	var num int
	fmt.Sscanf(base, "%d", &num)
	return num
}
