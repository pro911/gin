package render

import (
	"reflect"
	"strconv"
	"strings"
)

// processResponseTags processes all response tags (hexstring, emptyobject, emptyarray, emptyarrayint64)
func processResponseTags(obj any) any {
	val := reflect.ValueOf(obj)
	if !val.IsValid() {
		return obj
	}

	return processResponseTagsRecursive(val)
}

func processResponseTagsRecursive(val reflect.Value) reflect.Value {
	vKind := val.Kind()

	if vKind == reflect.Ptr {
		if val.IsNil() {
			return val
		}
		processed := processResponseTagsRecursive(val.Elem())
		if processed != val.Elem() {
			newPtr := reflect.New(val.Type().Elem())
			newPtr.Elem().Set(processed)
			return newPtr
		}
		return val
	}

	if vKind == reflect.Struct {
		tValue := val.Type()
		modified := false
		newStruct := reflect.New(tValue).Elem()

		for i := 0; i < val.NumField(); i++ {
			sf := tValue.Field(i)
			if sf.PkgPath != "" && !sf.Anonymous {
				newStruct.Field(i).Set(val.Field(i))
				continue
			}

			fieldVal := val.Field(i)
			jsonTag := sf.Tag.Get("json")

			// Handle hexstring tag - convert integers to hex strings (including slices)
			if strings.Contains(jsonTag, "hexstring") {
				if isIntegerType(fieldVal.Kind()) {
					// Single integer field
					hexStr := convertIntToHex(fieldVal)
					newStruct.Field(i).Set(hexStr)
					modified = true
					continue
				} else if fieldVal.Kind() == reflect.Slice && isIntegerType(fieldVal.Type().Elem().Kind()) {
					// Slice of integers - convert each element to hex string
					if !fieldVal.IsNil() {
						hexSlice := convertIntSliceToHexSlice(fieldVal)
						newStruct.Field(i).Set(hexSlice)
						modified = true
						continue
					}
				}
			}

			// Handle emptyobject tag - when field is nil, write empty object {}
			if containsTagOption(jsonTag, "emptyobject") {
				if fieldVal.Kind() == reflect.Ptr && fieldVal.IsNil() {
					// Create an empty struct for this field
					emptyObj := reflect.New(fieldVal.Type().Elem()).Elem()
					newStruct.Field(i).Set(emptyObj.Addr())
					modified = true
					continue
				}
			}

			// Handle emptyarray tag - when field is nil slice, write empty array []
			if containsTagOption(jsonTag, "emptyarray") {
				if fieldVal.Kind() == reflect.Slice && fieldVal.IsNil() {
					// Create an empty slice of the same type
					emptySlice := reflect.MakeSlice(fieldVal.Type(), 0, 0)
					newStruct.Field(i).Set(emptySlice)
					modified = true
					continue
				}
			}

			// Recursively process nested structures
			processed := processResponseTagsRecursive(fieldVal)
			newStruct.Field(i).Set(processed)
			if processed != fieldVal {
				modified = true
			}
		}

		if modified {
			return newStruct
		}
		return val
	}

	if vKind == reflect.Slice || vKind == reflect.Array {
		length := val.Len()
		newSlice := reflect.MakeSlice(val.Type(), length, length)
		modified := false

		for i := 0; i < length; i++ {
			processed := processResponseTagsRecursive(val.Index(i))
			newSlice.Index(i).Set(processed)
			if processed != val.Index(i) {
				modified = true
			}
		}

		if modified {
			return newSlice
		}
		return val
	}

	if vKind == reflect.Map {
		mapKeys := val.MapKeys()
		newMap := reflect.MakeMap(val.Type())
		modified := false

		for _, k := range mapKeys {
			v := val.MapIndex(k)
			processed := processResponseTagsRecursive(v)
			newMap.SetMapIndex(k, processed)
			if processed != v {
				modified = true
			}
		}

		if modified {
			return newMap
		}
		return val
	}

	return val
}

// isIntegerType checks if the kind is an integer type
func isIntegerType(kind reflect.Kind) bool {
	switch kind {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

// convertIntToHex converts an integer value to its hexadecimal string representation
func convertIntToHex(val reflect.Value) reflect.Value {
	var intVal int64

	switch val.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		intVal = val.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		intVal = int64(val.Uint())
	}

	hexStr := strconv.FormatInt(intVal, 16)
	result := reflect.ValueOf(hexStr)

	return result
}

// convertIntSliceToHexSlice converts a slice of integers to a slice of hex strings
func convertIntSliceToHexSlice(val reflect.Value) reflect.Value {
	length := val.Len()
	stringSliceType := reflect.SliceOf(reflect.TypeOf(""))
	newSlice := reflect.MakeSlice(stringSliceType, length, length)

	for i := 0; i < length; i++ {
		elem := val.Index(i)
		hexStr := convertIntToHex(elem)
		newSlice.Index(i).Set(hexStr)
	}

	return newSlice
}

// containsTagOption checks if a JSON tag string contains a specific tag option
func containsTagOption(tagString, tagToFind string) bool {
	if tagString == "" {
		return false
	}

	// Split by comma and check each part
	parts := strings.Split(tagString, ",")
	for _, part := range parts {
		// Trim spaces and check if it matches the tag we're looking for
		part = strings.TrimSpace(part)
		if part == tagToFind {
			return true
		}
	}

	return false
}

type User struct {
	UserId     int64    `json:"user_id,hexstring"`
	TeamIds    []*int64 `json:"team_ids,hexstring"`
	ProjectIds []int64  `json:"project_ids,hexstring"`
}
