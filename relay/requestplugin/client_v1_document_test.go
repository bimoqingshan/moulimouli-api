package requestplugin

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func clientV1OfficeArchive(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, xml := range parts {
		part, err := w.Create(name)
		require.NoError(t, err)
		_, err = part.Write([]byte(xml))
		require.NoError(t, err)
	}
	require.NoError(t, w.Close())
	return b.Bytes()
}

func TestClientV1DocumentText(t *testing.T) {
	book := clientV1OfficeArchive(t, map[string]string{
		"xl/workbook.xml":            `<workbook><sheets><sheet name="销售" r:id="r1"/><sheet name="Hidden" state="hidden" r:id="r2"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="r1" Target="/xl/worksheets/sheet4.xml"/><Relationship Id="r2" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml":       `<sst><si><r><t>净</t></r><r><t>额</t></r></si><si><t>Unused</t></si></sst>`,
		"xl/worksheets/sheet4.xml":   `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="C1"><f>SUM(B2:B3)</f><v>35</v></c></row><row><c t="inlineStr" r="A2"><is><t>本月</t></is></c></row><row hidden="1"><c><v>1234</v></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet1.xml":   `<worksheet><sheetData><row><c><v>999</v></c></row></sheetData></worksheet>`,
	})
	slides := clientV1OfficeArchive(t, map[string]string{
		"ppt/presentation.xml":            `<p:presentation><p:sldIdLst><p:sldId id="256" r:id="b"/><p:sldId id="257" r:id="a"/></p:sldIdLst></p:presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="a" Target="slides/slide1.xml"/><Relationship Id="b" Target="slides/slide2.xml"/></Relationships>`,
		"ppt/slides/slide1.xml":           `<p:sld><a:p><a:t>Second</a:t></a:p></p:sld>`,
		"ppt/slides/slide2.xml":           `<p:sld><a:p><a:t>First</a:t><a:t>!</a:t></a:p></p:sld>`,
		"ppt/notesSlides/notesSlide1.xml": `<a:p><a:t>Unused</a:t></a:p>`,
	})
	for _, tc := range []struct {
		name            string
		data            []byte
		status, content string
	}{
		{"deck.PPTX", slides, "read", "First!\nSecond"},
		{"sales.xlsx", book, "read", "[销售]\nA1=净额\tC1=35\nA2=本月"},
		{"report.pdf", testPDF("Quarterly budget", ""), "read", "Quarterly budget"},
		{"scan.pdf", testPDF("", ""), "no_text", ""},
		{"locked.pdf", testPDF("secret", "/Encrypt 4 0 R "), "unreadable", ""},
		{"broken.xlsx", []byte("PK"), "unreadable", ""},
		{"blank.docx", testDOCX(t, " "), "no_text", ""},
		{"other.doc", []byte("DOC"), "unsupported", ""},
		{"too-large.docx", make([]byte, 10<<20+1), "too_large", ""},
		{"long.docx", testDOCX(t, strings.Repeat("文", 32767)+"📝"), "partial", strings.Repeat("文", 32767)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text, status := ClientV1DocumentText(t.Context(), tc.name, "application/octet-stream", tc.data)
			require.Equal(t, tc.status, status)
			assert.Equal(t, tc.content, text)
		})
	}
}
