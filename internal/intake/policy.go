package intake

import (
	"bytes"
	"fmt"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

var activeExtensions = map[string]bool{
	".html":  true,
	".htm":   true,
	".xhtml": true,
	".svg":   true,
	".js":    true,
	".mjs":   true,
	".cjs":   true,
}

var activeMIMEs = map[string]bool{
	"text/html":                true,
	"application/xhtml+xml":    true,
	"image/svg+xml":            true,
	"application/javascript":   true,
	"text/javascript":          true,
	"application/ecmascript":   true,
	"text/ecmascript":          true,
	"application/x-javascript": true,
}

// These ASCII markers are scanned case-insensitively over the complete
// stream. The policy intentionally favors false rejection over accepting
// executable text disguised as passive text.
var activeMarkers = [][]byte{
	[]byte("<!doctype html"),
	[]byte("<html"),
	[]byte("<head"),
	[]byte("<body"),
	[]byte("<script"),
	[]byte("<iframe"),
	[]byte("<object"),
	[]byte("<embed"),
	[]byte("<svg"),
	[]byte("javascript:"),
	[]byte("async function "),
	[]byte("function "),
	[]byte("import "),
	[]byte("export "),
	[]byte("const "),
	[]byte("let "),
	[]byte("var "),
	[]byte("document."),
	[]byte("window."),
	[]byte("self."),
	[]byte("console."),
	[]byte("eval("),
	[]byte("alert("),
	[]byte("fetch("),
	[]byte("prompt("),
	[]byte("postmessage("),
	[]byte("xmlhttprequest"),
	[]byte("localstorage"),
	[]byte("sessionstorage"),
	[]byte("module.exports"),
	[]byte("require("),
	[]byte("process."),
	[]byte("globalthis"),
	[]byte("prototype"),
	[]byte("throw "),
	[]byte("return "),
	[]byte("class "),
	[]byte("await "),
	[]byte("yield "),
	[]byte("while("),
	[]byte("while ("),
	[]byte("for("),
	[]byte("for ("),
	[]byte("switch("),
	[]byte("switch ("),
	[]byte("catch("),
	[]byte("catch ("),
	[]byte("settimeout("),
	[]byte("setinterval("),
	[]byte("location="),
	[]byte("location."),
	[]byte("websocket("),
	[]byte("=>"),
	[]byte("addeventlistener("),
	[]byte("\"use strict\""),
	[]byte("'use strict'"),
}

var longestActiveMarker = func() int {
	maximum := 0
	for _, marker := range activeMarkers {
		if len(marker) > maximum {
			maximum = len(marker)
		}
	}
	return maximum
}()

func normalizeDeclaredMIME(value string) (string, error) {
	if strings.TrimSpace(value) == "" {
		return "", fmt.Errorf("%w: declared MIME is required", ErrInvalidRequest)
	}
	mediaType, _, err := mime.ParseMediaType(value)
	if err != nil || mediaType == "" {
		return "", fmt.Errorf("%w: malformed declared MIME", ErrInvalidRequest)
	}
	return strings.ToLower(mediaType), nil
}

type streamValidator interface {
	Write([]byte) (int, error)
	Finalize() error
}

// validateType establishes the only currently enabled complete policy. Other
// formats are disabled rather than accepted from a prefix or magic header.
func validateType(filename, declaredMIME string, prefix []byte) (streamValidator, error) {
	extension := strings.ToLower(filepath.Ext(filename))
	if activeExtensions[extension] || activeMIMEs[declaredMIME] {
		return nil, ErrActiveContent
	}
	if extension != ".txt" || declaredMIME != "text/plain" {
		return nil, ErrTypeMismatch
	}

	sniffed, _, err := mime.ParseMediaType(http.DetectContentType(prefix))
	if err != nil {
		return nil, ErrTypeMismatch
	}
	sniffed = strings.ToLower(sniffed)
	if activeMIMEs[sniffed] {
		return nil, ErrActiveContent
	}
	if sniffed != "text/plain" {
		return nil, ErrTypeMismatch
	}
	return &textValidator{}, nil
}

type textValidator struct {
	markerTail []byte
	utf8Tail   []byte
}

func (v *textValidator) Write(data []byte) (int, error) {
	if err := v.validateUTF8(data); err != nil {
		return 0, err
	}

	lower := make([]byte, len(v.markerTail)+len(data))
	copy(lower, v.markerTail)
	for index, value := range data {
		if value >= 'A' && value <= 'Z' {
			value += 'a' - 'A'
		}
		lower[len(v.markerTail)+index] = value
	}
	if containsMarkup(lower) {
		return 0, ErrActiveContent
	}
	for _, marker := range activeMarkers {
		if bytes.Contains(lower, marker) {
			return 0, ErrActiveContent
		}
	}

	keep := longestActiveMarker - 1
	if keep > len(lower) {
		keep = len(lower)
	}
	v.markerTail = append(v.markerTail[:0], lower[len(lower)-keep:]...)
	return len(data), nil
}

func containsMarkup(data []byte) bool {
	for index, value := range data {
		if value != '<' || index+1 >= len(data) {
			continue
		}
		next := data[index+1]
		if next == '!' || next == '?' || isASCIILetter(next) {
			return true
		}
		if next == '/' && index+2 < len(data) && isASCIILetter(data[index+2]) {
			return true
		}
	}
	return false
}

func isASCIILetter(value byte) bool {
	return value >= 'a' && value <= 'z'
}

func (v *textValidator) validateUTF8(data []byte) error {
	combined := make([]byte, len(v.utf8Tail)+len(data))
	copy(combined, v.utf8Tail)
	copy(combined[len(v.utf8Tail):], data)
	v.utf8Tail = v.utf8Tail[:0]

	for len(combined) > 0 {
		if !utf8.FullRune(combined) {
			v.utf8Tail = append(v.utf8Tail, combined...)
			return nil
		}
		runeValue, size := utf8.DecodeRune(combined)
		if runeValue == utf8.RuneError && size == 1 {
			return ErrTypeMismatch
		}
		if runeValue == 0 {
			return ErrTypeMismatch
		}
		combined = combined[size:]
	}
	return nil
}

func (v *textValidator) Finalize() error {
	if len(v.utf8Tail) != 0 {
		return ErrTypeMismatch
	}
	return nil
}
