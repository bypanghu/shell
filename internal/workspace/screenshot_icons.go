package workspace

import "github.com/egoist/mygo/ui"

func screenshotIcon(path string) *ui.SVG {
	svg, _ := ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
	return svg
}

var shotTools = []struct {
	tool shotTool
	icon *ui.SVG
}{
	{shotSelect, shotSelectIcon},
	{shotCrop, screenshotIcon("M6 2v14a2 2 0 0 0 2 2h14M2 6h14a2 2 0 0 1 2 2v14")},
	{shotPen, screenshotIcon("M17 3a2.8 2.8 0 0 1 4 4L8 20l-5 1 1-5ZM15 5l4 4")},
	{shotLine, screenshotIcon("M5 12h14")},
	{shotArrow, screenshotIcon("M7 17 17 7M7 7h10v10")},
	{shotBox, screenshotIcon("M5 3h14a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2Z")},
	{shotText, screenshotIcon("M5 7V4h14v3M12 4v16m-3 0h6")},
	{shotBlur, screenshotIcon("M12 3c2 5 7 8 7 12a7 7 0 1 1-14 0c0-4 5-7 7-12ZM8 15a4 4 0 0 0 4 4")},
	{shotCover, screenshotIcon("M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11Z")},
}
var shotUndoIcon = screenshotIcon("m9 14-5-5 5-5M4 9h10a6 6 0 0 1 0 12h-3")
var shotRedoIcon = screenshotIcon("m15 14 5-5-5-5m5 5H10a6 6 0 0 0 0 12h3")
var shotDeleteIcon = screenshotIcon("M3 6h18M8 6V4h8v2m-9 0 1 14h8l1-14")
var shotSaveIcon = screenshotIcon("M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M7 10l5 5 5-5M12 15V3")
var shotCopyIcon = screenshotIcon("M9 9h11v11H9zM5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1")
var shotPinIcon = screenshotIcon("M12 17v5M9 10.76a2 2 0 0 1-1.11 1.79l-1.78.9A2 2 0 0 0 5 15.24V16a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1v-.76a2 2 0 0 0-1.11-1.79l-1.78-.9A2 2 0 0 1 15 10.76V7a1 1 0 0 1 1-1 2 2 0 0 0 0-4H8a2 2 0 0 0 0 4 1 1 0 0 1 1 1z")
