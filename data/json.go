package data

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

func marshalValue(value any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encoding value: %w", err)
	}

	return bytes.TrimRight(buffer.Bytes(), "\n"), nil
}

func decodeValue(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("decoding value: %w", err)
	}

	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errTrailingData
	}

	return value, nil
}

const (
	keyCurStart = "CurStart"
	keyCurEnd   = "CurEnd"
	// The portal misspells the address key.
	keyAddress = "Adress" //nolint:misspell // key of the portal API
)

var errTrailingData = errors.New("unexpected data after the JSON value")

type valuer interface {
	ToValue() map[string]any
}

func toValues[T valuer](items []T) []any {
	values := make([]any, 0, len(items))
	for index := range items {
		values = append(values, items[index].ToValue())
	}

	return values
}

func hydrateAll[T any](objects []map[string]any, hydrate func(any) T) []T {
	if len(objects) == 0 {
		return nil
	}

	items := make([]T, 0, len(objects))
	for _, object := range objects {
		items = append(items, hydrate(object))
	}

	return items
}
