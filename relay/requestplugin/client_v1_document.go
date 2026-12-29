package requestplugin

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"path"
	"strconv"
	"strings"
	"time"
)

// ClientV1DocumentText reads only the bytes in the current upload. The text
// budget counts UTF-16 units, as in the relay's PDF and DOCX readers.
func ClientV1DocumentText(ctx context.Context, name, mime string, data []byte) (text, status string) {
	const maxChars = 32 << 10
	mime, _, _ = strings.Cut(strings.ToLower(mime), ";")
	ext := strings.ToLower(path.Ext(name))
	var result extractedText
	switch format := textFormat(mime, name); format {
	case formatDOCX, formatPDF:
		result = readDocument(ctx, mediaItem{raw: data}, format, maxChars)
	default:
		book := ext == ".xlsx" || mime == "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
		deck := ext == ".pptx" || mime == "application/vnd.openxmlformats-officedocument.presentationml.presentation"
		if !book && !deck {
			return "", uncheckedUnsupported
		}
		if len(data) > maxDocumentBytes {
			return "", uncheckedTooLarge
		}
		wait, cancel := context.WithTimeout(ctx, documentWait)
		defer cancel()
		select {
		case documentSlots <- struct{}{}:
		case <-wait.Done():
			return "", uncheckedBusy
		}
		defer func() { <-documentSlots }()
		reader := clientV1Office{ctx: ctx, deadline: time.Now().Add(documentTimeout), remaining: maxDOCXXMLBytes, sink: textSink{max: maxChars}}
		if err := reader.read(data, book); err != nil {
			if !errors.Is(err, errOfficeLimit) {
				return "", uncheckedUnreadable
			}
			if strings.TrimSpace(reader.sink.text.String()) == "" {
				return "", uncheckedTooLarge
			}
			reader.sink.truncated = true
		}
		result = extractedText{text: reader.sink.text.String(), truncated: reader.sink.truncated}
	}
	if result.unchecked != "" {
		return "", result.unchecked
	}
	text = strings.TrimSpace(result.text)
	switch {
	case text == "" && result.truncated:
		return "", uncheckedTooLarge
	case text == "":
		return "", uncheckedNoText
	case result.truncated:
		return text, "partial"
	default:
		return text, "read"
	}
}

var errOfficeLimit = errors.New("office document reading limit reached")

// All parts share the decompression, XML and time budgets. No archive path
// is opened on disk and external relationships are never resolved.
type clientV1Office struct {
	ctx       context.Context
	files     map[string]*zip.File
	deadline  time.Time
	remaining int64
	sink      textSink
}

func (o *clientV1Office) scan(name string, visit func(xml.Token) error) error {
	file := o.files[name]
	if file == nil {
		return zip.ErrFormat
	}
	r, err := file.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	input := io.LimitedReader{R: r, N: o.remaining + 1}
	decoder := xml.NewDecoder(&input)
	depth := 0
	for i := 0; ; i++ {
		if i%1024 == 0 && (o.ctx.Err() != nil || time.Now().After(o.deadline)) {
			return errOfficeLimit
		}
		token, err := decoder.Token()
		if input.N <= 0 {
			return errOfficeLimit
		}
		if errors.Is(err, io.EOF) {
			o.remaining = input.N - 1
			return nil
		}
		if err != nil {
			return err
		}
		switch token.(type) {
		case xml.StartElement:
			depth++
			if depth > maxDOCXDepth {
				return zip.ErrFormat
			}
		case xml.EndElement:
			depth--
		}
		if err := visit(token); err != nil {
			return err
		}
		if o.sink.truncated {
			return errOfficeLimit
		}
	}
}

func officeAttr(element xml.StartElement, name string) string {
	for _, a := range element.Attr {
		if a.Name.Local == name && (name != "id" || a.Name.Space != "") {
			return a.Value
		}
	}
	return ""
}

func (o *clientV1Office) read(data []byte, book bool) error {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if len(archive.File) > 10000 {
		return errOfficeLimit
	}
	o.files = make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File {
		o.files[file.Name] = file
	}
	dir, manifest, tag, part := "ppt", "presentation.xml", "sldId", "slides"
	if book {
		dir, manifest, tag, part = "xl", "workbook.xml", "sheet", "worksheets"
	}
	rels := make(map[string]string)
	err = o.scan(dir+"/_rels/"+manifest+".rels", func(tok xml.Token) error {
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local != "Relationship" || officeAttr(el, "TargetMode") == "External" {
			return nil
		}
		target := officeAttr(el, "Target")
		if !strings.HasPrefix(target, "/") {
			target = path.Join(dir, target)
		}
		target = strings.TrimPrefix(path.Clean(target), "/")
		if strings.HasPrefix(target, dir+"/"+part+"/") && strings.HasSuffix(target, ".xml") {
			if len(rels) >= 10000 {
				return errOfficeLimit
			}
			rels[officeAttr(el, "Id")] = target
		}
		return nil
	})
	if err != nil {
		return err
	}
	type entry struct{ file, name string }
	var entries []entry
	err = o.scan(dir+"/"+manifest, func(tok xml.Token) error {
		el, ok := tok.(xml.StartElement)
		if !ok || el.Name.Local != tag {
			return nil
		}
		if state := officeAttr(el, "state"); state == "hidden" || state == "veryHidden" {
			return nil
		}
		if len(entries) >= 10000 {
			return errOfficeLimit
		}
		file := rels[officeAttr(el, "id")]
		if file == "" {
			return zip.ErrFormat
		}
		entries = append(entries, entry{file, officeAttr(el, "name")})
		return nil
	})
	if err != nil {
		return err
	}
	var shared []string
	if book && o.files["xl/sharedStrings.xml"] != nil {
		shared, err = o.sharedStrings()
		if err != nil {
			return err
		}
	}
	for _, entry := range entries {
		o.sink.newline()
		if book {
			err = o.sheet(entry.file, entry.name, shared)
		} else {
			err = o.slide(entry.file)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (o *clientV1Office) slide(file string) error {
	var hidden, text bool
	return o.scan(file, func(tok xml.Token) error {
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "sld":
				show := officeAttr(el, "show")
				hidden = show == "0" || show == "false"
			case "t":
				text = !hidden
			case "br":
				o.sink.newline()
			}
		case xml.CharData:
			if text {
				o.sink.write(string(el))
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "t":
				text = false
			case "p":
				o.sink.newline()
			}
		}
		return nil
	})
}

func (o *clientV1Office) sharedStrings() ([]string, error) {
	var values []string
	var value strings.Builder
	var text, phonetic bool
	err := o.scan("xl/sharedStrings.xml", func(tok xml.Token) error {
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "rPh":
				phonetic = true
			case "t":
				text = !phonetic
			}
		case xml.CharData:
			if text {
				value.Write(el)
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "rPh":
				phonetic = false
			case "t":
				text = false
			case "si":
				if len(values) >= 200000 {
					return errOfficeLimit
				}
				values = append(values, value.String())
				value.Reset()
			}
		}
		return nil
	})
	return values, err
}

// Read visible cells in row order, keeping coordinates for sparse rows.
// Formulae are not evaluated. Only their cached values are included.
func (o *clientV1Office) sheet(file, name string, shared []string) error {
	var started, hidden, inCell, inValue, hasCell bool
	var ref, kind string
	var buf strings.Builder
	return o.scan(file, func(tok xml.Token) error {
		switch el := tok.(type) {
		case xml.StartElement:
			switch el.Name.Local {
			case "row":
				h := officeAttr(el, "hidden")
				hidden = h == "true" || h == "1"
				hasCell = false
			case "c":
				ref, kind = officeAttr(el, "r"), officeAttr(el, "t")
				inCell = !hidden
				buf.Reset()
			case "v", "t":
				inValue = inCell
			}
		case xml.CharData:
			if inValue {
				buf.Write(el)
			}
		case xml.EndElement:
			switch el.Name.Local {
			case "v", "t":
				inValue = false
			case "row":
				o.sink.newline()
			case "c":
				inCell = false
				if buf.Len() == 0 {
					return nil
				}
				value := buf.String()
				switch kind {
				case "s":
					index, err := strconv.Atoi(strings.TrimSpace(value))
					if err != nil || index < 0 || index >= len(shared) {
						return zip.ErrFormat
					}
					value = shared[index]
				case "b":
					if value == "1" {
						value = "TRUE"
					} else if value == "0" {
						value = "FALSE"
					}
				}
				if value == "" {
					return nil
				}
				if !started && name != "" {
					o.sink.write("[" + name + "]\n")
				}
				if hasCell {
					o.sink.writeRune('\t')
				}
				if ref != "" {
					o.sink.write(ref + "=")
				}
				o.sink.write(value)
				started, hasCell = true, true
			}
		}
		return nil
	})
}
