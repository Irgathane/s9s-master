package main

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type unitFileView struct {
	win      fyne.Window
	onBack   func()
	fileView *widget.RichText
}

func newUnitFileView(w fyne.Window, onBack func()) *unitFileView {
	return &unitFileView{
		win:    w,
		onBack: onBack,
	}
}

func (v *unitFileView) content() fyne.CanvasObject {
	v.fileView = widget.NewRichText()
	v.fileView.Wrapping = fyne.TextWrapWord
	v.fileView.Scroll = fyne.ScrollBoth
	v.fileView.Segments = nil

	backBtn := widget.NewButton("← Back", func() {
		if v.onBack != nil {
			v.onBack()
		}
	})
	backBtn.Importance = widget.LowImportance

	header := container.NewBorder(nil, nil, backBtn, nil, widget.NewLabel(""))
	body := container.NewBorder(header, nil, nil, nil,
		container.NewScroll(v.fileView))
	return body
}

func (v *unitFileView) setUnitFile(name, content string) {
	v.fileView.Segments = []widget.RichTextSegment{
		&widget.TextSegment{
			Text:  name,
			Style: widget.RichTextStyle{TextStyle: fyne.TextStyle{Bold: true}, SizeName: theme.SizeNameSubHeadingText},
		},
		&widget.TextSegment{Text: "\n\n"},
		&widget.TextSegment{
			Text:  content,
			Style: widget.RichTextStyle{SizeName: theme.SizeNameCaptionText, TextStyle: fyne.TextStyle{Monospace: true}},
		},
	}
	v.fileView.Refresh()
}
