package workbench

import (
	"net/url"
	"strconv"
	"strings"

	"zcode-native/internal/contracts"
)

func (v *View) openOfficeCellLink(tab contracts.SidePaneTab, office contracts.OfficePreviewView, href string) {
	href = contracts.SanitizeOfficeHref(href)
	if href == "" {
		return
	}
	if !strings.HasPrefix(href, "#") {
		v.officeRuntime(tab.ID).linkPending = href
		return
	}
	// 引擎只暴露已解析的 #sheet!A1；UI 再以当前模型核对身份/范围，未知锚点拒绝。
	anchor, err := url.PathUnescape(href[1:])
	if err != nil {
		return
	}
	name, address, ok := strings.Cut(anchor, "!")
	if !ok || strings.Contains(address, "!") {
		return
	}
	row, col, ok := officeAnchorCell(address)
	if !ok {
		return
	}
	for index, sheet := range office.Model.Sheets {
		if sheet.Name != name || row >= sheet.Rows || col >= sheet.Columns {
			continue
		}
		if !v.setOfficeSheet(tab, office, index) {
			return
		}
		grid := v.officeGrid(tab.ID, office.Version, index)
		grid.jump = &officeGridPoint{row, col}
		return
	}
}

func officeAnchorCell(address string) (row, col int, ok bool) {
	address = strings.ReplaceAll(address, "$", "")
	i := 0
	for i < len(address) && address[i] >= 'A' && address[i] <= 'Z' {
		col = col*26 + int(address[i]-'A'+1)
		if col > contracts.OfficeMaxColumns {
			return 0, 0, false
		}
		i++
	}
	if i == 0 || i == len(address) {
		return 0, 0, false
	}
	for _, digit := range address[i:] {
		if digit < '0' || digit > '9' {
			return 0, 0, false
		}
	}
	row, err := strconv.Atoi(address[i:])
	if err != nil || row < 1 || row > contracts.OfficeMaxRows {
		return 0, 0, false
	}
	return row - 1, col - 1, true
}
