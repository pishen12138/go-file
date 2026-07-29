package httpsecurity

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"reflect"
	"strings"
)

// RequireJSONContentType accepts application/json with no parameters, or with
// only charset=utf-8. Duplicate, malformed, and JSON-like media types fail.
func RequireJSONContentType(r *http.Request) error {
	values, found := headerValuesFold(r.Header, "Content-Type")
	if !found || len(values) != 1 {
		return ErrJSONContentType
	}
	value := strings.TrimSpace(values[0])
	if value == "" || strings.Contains(value, ",") {
		return ErrJSONContentType
	}
	mediaType, params, err := mime.ParseMediaType(value)
	if err != nil || mediaType != "application/json" {
		return ErrJSONContentType
	}
	for key, value := range params {
		if !strings.EqualFold(key, "charset") || !strings.EqualFold(value, "utf-8") {
			return ErrJSONContentType
		}
	}
	return nil
}

// DecodeJSONBody validates Content-Type, enforces maxBytes while streaming,
// rejects unknown object fields, and requires exactly one JSON value.
func DecodeJSONBody(r *http.Request, dst interface{}, maxBytes int64) error {
	if err := RequireJSONContentType(r); err != nil {
		return err
	}
	if maxBytes <= 0 || maxBytes == math.MaxInt64 {
		return ErrInvalidJSONLimit
	}
	if r.Body == nil {
		return ErrJSONBodyEmpty
	}

	limited := &io.LimitedReader{R: r.Body, N: maxBytes + 1}
	body, err := io.ReadAll(limited)
	if err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	if limited.N == 0 {
		return ErrJSONBodyTooLarge
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return ErrJSONBodyEmpty
	}
	if err := rejectDuplicateJSONFields(body, exactJSONFields(dst)); err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()

	if err := decoder.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}

	var extra interface{}
	err = decoder.Decode(&extra)
	if err == nil {
		return ErrJSONMultipleValues
	}
	if !errors.Is(err, io.EOF) {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func rejectDuplicateJSONFields(body []byte, rootFields map[string]bool) error {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := scanJSONValue(decoder, rootFields); err != nil {
		return err
	}
	var extra interface{}
	if err := decoder.Decode(&extra); err == nil {
		return ErrJSONMultipleValues
	} else if !errors.Is(err, io.EOF) {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func scanJSONValue(decoder *json.Decoder, allowedFields map[string]bool) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]bool)
		for decoder.More() {
			nameToken, err := decoder.Token()
			if err != nil {
				return fmt.Errorf("invalid JSON body: %w", err)
			}
			name, ok := nameToken.(string)
			if !ok {
				return fmt.Errorf("invalid JSON body: object field is not a string")
			}
			folded := strings.ToLower(name)
			if seen[folded] {
				return ErrJSONDuplicateField
			}
			if allowedFields != nil && !allowedFields[name] {
				return fmt.Errorf("invalid JSON body: unknown field %q", name)
			}
			seen[folded] = true
			if err := scanJSONValue(decoder, nil); err != nil {
				return err
			}
		}
	case '[':
		for decoder.More() {
			if err := scanJSONValue(decoder, nil); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("invalid JSON body: unexpected delimiter")
	}
	if _, err := decoder.Token(); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func exactJSONFields(destination interface{}) map[string]bool {
	typeOf := reflect.TypeOf(destination)
	if typeOf == nil || typeOf.Kind() != reflect.Ptr {
		return nil
	}
	typeOf = typeOf.Elem()
	if typeOf.Kind() != reflect.Struct {
		return nil
	}
	fields := make(map[string]bool, typeOf.NumField())
	for index := 0; index < typeOf.NumField(); index++ {
		field := typeOf.Field(index)
		if field.PkgPath != "" {
			continue
		}
		name := strings.Split(field.Tag.Get("json"), ",")[0]
		if name == "-" {
			continue
		}
		if name == "" {
			name = field.Name
		}
		fields[name] = true
	}
	return fields
}
