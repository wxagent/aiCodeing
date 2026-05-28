package services

import (
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

const maxExcelRows = 500

// ExcelToHTML 读取 Excel 文件并生成为带样式的 HTML（含 sheet 切换标签）
func ExcelToHTML(path string) (string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return "", fmt.Errorf("打开 Excel 文件失败: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return "", fmt.Errorf("Excel 文件没有工作表")
	}

	// 样式缓存: styleID -> CSS class name
	styleCache := make(map[int]string)
	styleGenerated := make(map[int]bool)
	nextClass := 1

	getStyleClass := func(styleID int) string {
		if c, ok := styleCache[styleID]; ok {
			return c
		}
		name := fmt.Sprintf("xls-%d", nextClass)
		nextClass++
		styleCache[styleID] = name
		return name
	}

	// 收集所有用到的样式 CSS
	var styleDefs []string

	var sheetDivs []string
	var tabItems []string

	for si, sheet := range sheets {
		rows, err := f.GetRows(sheet)
		if err != nil {
			continue
		}
		if len(rows) == 0 {
			continue
		}

		// 合并单元格
		merged, _ := f.GetMergeCells(sheet)
		mergedMap := make(map[string]string)
		for _, m := range merged {
			mergedMap[m.GetStartAxis()] = m.GetEndAxis()
		}

		// 读取列宽
		colWidths := make(map[int]float64)
		for col := 0; col < maxColLen(rows); col++ {
			colName, _ := excelize.ColumnNumberToName(col + 1)
			if w, err := f.GetColWidth(sheet, colName); err == nil {
				colWidths[col] = w
			}
		}

		// sheet 显示/隐藏
		display := "none"
		if si == 0 {
			display = ""
		}

		var sb strings.Builder
		sb.WriteString(fmt.Sprintf(`<div class="xls-sheet" id="xls-sheet-%d" style="display:%s">`, si, display))
		sb.WriteString(`<table class="excel-table">`)

		rowLimit := len(rows)
		truncated := false
		if rowLimit > maxExcelRows {
			rowLimit = maxExcelRows
			truncated = true
		}

		for ri := 0; ri < rowLimit; ri++ {
			row := rows[ri]
			sb.WriteString("<tr>")

			colLen := len(row)
			if colLen < 1 {
				colLen = 1
			}

			for ci := 0; ci < colLen; ci++ {
				cellRef, _ := excelize.CoordinatesToCellName(ci+1, ri+1)

				// 跳过合并单元格（非起始单元格）
				if isMergedChild(cellRef, mergedMap) {
					continue
				}

				// 合并范围
				colspan := 1
				rowspan := 1
				if endRef, ok := mergedMap[cellRef]; ok {
					sc, er, _ := excelize.CellNameToCoordinates(endRef)
					if er > 0 {
						startCol, startRow, _ := excelize.CellNameToCoordinates(cellRef)
						if startCol > 0 && startRow > 0 {
							colspan = sc - startCol + 1
							if sr, err := strconv.Atoi(endRef[1:]); err == nil {
								rowspan = sr - startRow + 1
							} else {
								_, endRow, _ := excelize.CellNameToCoordinates(endRef)
								rowspan = endRow - startRow + 1
							}
						}
					}
				}

				// 单元格样式
				styleID, _ := f.GetCellStyle(sheet, cellRef)
				cellType := "td"
				cellStyle := ""

				if styleID > 0 && !styleGenerated[styleID] {
					styleGenerated[styleID] = true
					className := getStyleClass(styleID)
					cellStyle = fmt.Sprintf(` class="%s"`, className)

					style, err := f.GetStyle(styleID)
					if err == nil {
						var css []string
						if style.Font != nil {
							if style.Font.Bold {
								css = append(css, "font-weight:bold")
							}
							if style.Font.Italic {
								css = append(css, "font-style:italic")
							}
							if style.Font.Color != "" {
								css = append(css, "color:#"+style.Font.Color)
							}
							if style.Font.Size > 0 {
								css = append(css, fmt.Sprintf("font-size:%.1fpt", style.Font.Size))
							}
						}
						if style.Fill.Pattern == 1 && len(style.Fill.Color) > 0 {
							css = append(css, "background-color:#"+style.Fill.Color[0])
						}
						if len(css) > 0 {
							styleDefs = append(styleDefs, fmt.Sprintf(".%s{%s}", className, strings.Join(css, ";")))
						}
					}
				} else if styleID > 0 {
					className := getStyleClass(styleID)
					cellStyle = fmt.Sprintf(` class="%s"`, className)
				}

				// 如果是第一行，用 th
				if ri == 0 {
					cellType = "th"
				}

				// 宽度
				widthStyle := ""
				if w, ok := colWidths[ci]; ok && w > 0 {
					px := int(math.Round(w * 7.5))
					if px < 40 {
						px = 40
					}
					widthStyle = fmt.Sprintf(` style="min-width:%dpx"`, px)
				}

				cellValue := ""
				if ci < len(row) {
					cellValue = html.EscapeString(row[ci])
				}

				attrs := fmt.Sprintf(`%s%s%s`, cellStyle, widthStyle, attrsSpan(colspan, rowspan))
				sb.WriteString(fmt.Sprintf("<%s%s>%s</%s>", cellType, attrs, cellValue, cellType))
			}
			sb.WriteString("</tr>\n")
		}

		sb.WriteString("</table>")

		if truncated {
			sb.WriteString(fmt.Sprintf(`<p class="xls-truncated">&#x26A0;&#xFE0F; 仅显示前 %d 行，下载原文件查看完整内容</p>`, maxExcelRows))
		}

		sb.WriteString("</div>")
		sheetDivs = append(sheetDivs, sb.String())

		// 标签页
		active := ""
		if si == 0 {
			active = ` class="active"`
		}
		tabItems = append(tabItems, fmt.Sprintf(`<span%s onclick="switchSheet(%d,this)">%s</span>`, active, si, html.EscapeString(sheet)))
	}

	if len(sheetDivs) == 0 {
		return "<p>（空表格，无数据可显示）</p>", nil
	}

	// 组装最终 HTML
	var buf strings.Builder
	buf.WriteString(`<div class="xls-wrapper">`)

	// 内置样式
	buf.WriteString(`<style>
	.xls-tabs{padding:8px 0;border-bottom:1px solid #d0d7de;margin-bottom:12px;display:flex;gap:2px;flex-wrap:wrap;background:#fff;position:sticky;top:0;z-index:10}
	.xls-tabs span{padding:6px 16px;cursor:pointer;border-radius:6px 6px 0 0;font-size:0.85rem;color:#666;transition:all 0.15s;user-select:none}
	.xls-tabs span:hover{background:#f0f4ff}
	.xls-tabs span.active{background:#4a90d9;color:#fff;font-weight:500}
	.xls-truncated{padding:8px 12px;background:#fff3cd;color:#856404;border-radius:6px;font-size:0.85rem;margin:12px 0}
	</style>`)

	// 样式定义
	if len(styleDefs) > 0 {
		buf.WriteString(`<style>`)
		buf.WriteString(strings.Join(styleDefs, ""))
		buf.WriteString(`</style>`)
	}

	// sheet 标签
	if len(tabItems) > 1 {
		buf.WriteString(`<div class="xls-tabs">`)
		buf.WriteString(strings.Join(tabItems, ""))
		buf.WriteString(`</div>`)
	}

	// sheet 内容
	buf.WriteString(strings.Join(sheetDivs, "\n"))

	// 切换 JS
	if len(tabItems) > 1 {
		buf.WriteString(`<script>
	function switchSheet(idx,el){
		var parent=el.parentNode;
		for(var i=0;i<parent.children.length;i++)parent.children[i].classList.remove("active");
		el.classList.add("active");
		var sheets=parent.nextElementSibling;
		while(sheets&&sheets.nodeType===3)sheets=sheets.nextElementSibling;
		if(sheets){
			for(var i=0;i<sheets.children.length;i++){
				sheets.children[i].style.display=i===idx?"":"none";
			}
		}
	}
	</script>`)
	}

	buf.WriteString(`</div>`)
	return buf.String(), nil
}

func maxColLen(rows [][]string) int {
	n := 0
	for _, r := range rows {
		if len(r) > n {
			n = len(r)
		}
	}
	return n
}

func isMergedChild(cellRef string, mergedMap map[string]string) bool {
	col, row, err := excelize.CellNameToCoordinates(cellRef)
	if err != nil {
		return false
	}
	for startRef, endRef := range mergedMap {
		sc, sr, _ := excelize.CellNameToCoordinates(startRef)
		ec, er, _ := excelize.CellNameToCoordinates(endRef)
		if sc > 0 && sr > 0 && ec > 0 && er > 0 {
			if col >= sc && col <= ec && row >= sr && row <= er {
				if col != sc || row != sr {
					return true
				}
			}
		}
	}
	return false
}

func attrsSpan(colspan, rowspan int) string {
	var parts []string
	if colspan > 1 {
		parts = append(parts, fmt.Sprintf(`colspan="%d"`, colspan))
	}
	if rowspan > 1 {
		parts = append(parts, fmt.Sprintf(`rowspan="%d"`, rowspan))
	}
	if len(parts) > 0 {
		return " " + strings.Join(parts, " ")
	}
	return ""
}
