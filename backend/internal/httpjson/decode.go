package httpjson

import (
	"encoding/json"
	"errors"
)

var errInvalidObject = errors.New("invalid JSON object")

// DecodeObject requires exactly the named fields and rejects duplicate JSON members.
func DecodeObject(decoder *json.Decoder, fields map[string]any) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('{') {
		return errInvalidObject
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok || fields[name] == nil {
			return errInvalidObject
		}
		if err := decoder.Decode(fields[name]); err != nil {
			return err
		}
		delete(fields, name)
	}
	token, err = decoder.Token()
	if err != nil {
		return err
	}
	if token != json.Delim('}') || len(fields) != 0 {
		return errInvalidObject
	}
	return nil
}
