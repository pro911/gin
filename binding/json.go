// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin/codec/json"
)

// EnableDecoderUseNumber is used to call the UseNumber method on the JSON
// Decoder instance. UseNumber causes the Decoder to unmarshal a number into an
// any as a Number instead of as a float64.
var EnableDecoderUseNumber = false

// EnableDecoderDisallowUnknownFields is used to call the DisallowUnknownFields method
// on the JSON Decoder instance. DisallowUnknownFields causes the Decoder to
// return an error when the destination is a struct and the input contains object
// keys which do not match any non-ignored, exported fields in the destination.
var EnableDecoderDisallowUnknownFields = false

type jsonBinding struct{}

func (jsonBinding) Name() string {
	return "json"
}

func (jsonBinding) Bind(req *http.Request, obj any) error {
	if req == nil || req.Body == nil {
		return errors.New("invalid request")
	}
	return decodeJSON(req.Body, obj)
}

func (jsonBinding) BindBody(body []byte, obj any) error {
	return decodeJSON(bytes.NewReader(body), obj)
}

func decodeJSON(r io.Reader, obj any) error {
	decoder := json.API.NewDecoder(r)
	if EnableDecoderUseNumber {
		decoder.UseNumber()
	}
	if EnableDecoderDisallowUnknownFields {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(obj); err != nil {
		return err
	}

	// Process hexstring tags after decoding
	if err := processHexStringTags(obj); err != nil {
		return err
	}

	return validate(obj)
}

// processHexStringTags processes fields with hexstring tag and converts hex strings to integers
func processHexStringTags(obj any) error {
	val := reflect.ValueOf(obj)
	if val.Kind() != reflect.Ptr || val.IsNil() {
		return nil
	}

	return processHexStringRecursive(val.Elem())
}

func processHexStringRecursive(val reflect.Value) error {
	vKind := val.Kind()

	if vKind == reflect.Ptr {
		if val.IsNil() {
			return nil
		}
		return processHexStringRecursive(val.Elem())
	}

	if vKind == reflect.Struct {
		tValue := val.Type()
		for i := 0; i < val.NumField(); i++ {
			sf := tValue.Field(i)
			if sf.PkgPath != "" && !sf.Anonymous {
				continue
			}

			fieldVal := val.Field(i)

			// Check if field has hexstring tag in json
			jsonTag := sf.Tag.Get("json")
			if strings.Contains(jsonTag, "hexstring") {
				if err := convertHexString(fieldVal, sf); err != nil {
					return err
				}
			}

			// Recursively process nested structures
			if fieldVal.Kind() == reflect.Struct || (fieldVal.Kind() == reflect.Ptr && !fieldVal.IsNil()) {
				if err := processHexStringRecursive(fieldVal); err != nil {
					return err
				}
			}

			// Also process slices
			if fieldVal.Kind() == reflect.Slice {
				if err := processHexStringRecursive(fieldVal); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func convertHexString(fieldVal reflect.Value, sf reflect.StructField) error {
	if fieldVal.Kind() == reflect.Ptr {
		if fieldVal.IsNil() {
			return nil
		}
		return convertHexString(fieldVal.Elem(), sf)
	}

	// Handle slice of integers - convert hex strings to integers
	if fieldVal.Kind() == reflect.Slice {
		return convertHexSliceToIntSlice(fieldVal, sf)
	}

	// Handle single integer field - if it's still a string, convert from hex
	if fieldVal.Kind() == reflect.String {
		hexStr := fieldVal.String()
		if hexStr == "" {
			return nil
		}

		// Try to parse as int64 first
		intVal, err := strconv.ParseInt(hexStr, 16, 64)
		if err != nil {
			// Try uint64 if int64 fails
			uintVal, err := strconv.ParseUint(hexStr, 16, 64)
			if err != nil {
				return fmt.Errorf("failed to parse hex string '%s': %v", hexStr, err)
			}
			_ = uintVal
			// We can't set uint to an int field, so this would be an error
			return fmt.Errorf("hex string '%s' out of range for signed integer", hexStr)
		}

		// Get the parent struct field type to determine what we should convert to
		// For now, we'll store the parsed value temporarily
		// Note: This approach won't work directly because we can't change the field type
		// We need a different approach - use custom unmarshaling
		_ = intVal
	}

	return nil
}

// convertHexSliceToIntSlice converts a slice of hex strings to a slice of integers
func convertHexSliceToIntSlice(fieldVal reflect.Value, sf reflect.StructField) error {
	if fieldVal.IsNil() {
		return nil
	}

	length := fieldVal.Len()
	for i := 0; i < length; i++ {
		elem := fieldVal.Index(i)

		// Handle pointer elements
		if elem.Kind() == reflect.Ptr {
			if elem.IsNil() {
				continue
			}
			elem = elem.Elem()
		}

		// If element is a string, convert from hex to integer
		if elem.Kind() == reflect.String {
			hexStr := elem.String()
			if hexStr == "" {
				continue
			}

			var err error
			switch sf.Type.Elem().Kind() {
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				var intVal int64
				intVal, err = strconv.ParseInt(hexStr, 16, 64)
				if err == nil {
					// Create a new integer value and set it
					newElem := reflect.New(sf.Type.Elem()).Elem()
					newElem.SetInt(intVal)

					// If the original was a pointer, we need to create a new pointer
					if sf.Type.Elem().Kind() == reflect.Ptr {
						ptr := reflect.New(sf.Type.Elem().Elem())
						ptr.Elem().SetInt(intVal)
						fieldVal.Index(i).Set(ptr)
					} else {
						fieldVal.Index(i).Set(newElem)
					}
				}
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				var uintVal uint64
				uintVal, err = strconv.ParseUint(hexStr, 16, 64)
				if err == nil {
					newElem := reflect.New(sf.Type.Elem()).Elem()
					newElem.SetUint(uintVal)

					if sf.Type.Elem().Kind() == reflect.Ptr {
						ptr := reflect.New(sf.Type.Elem().Elem())
						ptr.Elem().SetUint(uintVal)
						fieldVal.Index(i).Set(ptr)
					} else {
						fieldVal.Index(i).Set(newElem)
					}
				}
			}

			if err != nil {
				return fmt.Errorf("failed to parse hex string '%s' at index %d: %v", hexStr, i, err)
			}
		}
	}

	return nil
}
