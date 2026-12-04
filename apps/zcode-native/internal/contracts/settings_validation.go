package contracts

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
)

func settingsType[T any]() reflect.Type { return reflect.TypeOf((*T)(nil)).Elem() }
func validateSettingsJSON(raw []byte, typ reflect.Type, strict bool) error {
	return validateSettingsValue(raw, typ, strict, "")
}
func validateSettingsValue(raw []byte, typ reflect.Type, strict bool, path string) error {
	raw = bytes.TrimSpace(raw)
	if bytes.Equal(raw, []byte("null")) {
		if path == "gitCommitMessageModelSelection" {
			return nil
		}
		return fmt.Errorf("%s 不允许 null", path)
	}
	if typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch typ.Kind() {
	case reflect.Struct:
		if len(raw) == 0 || raw[0] != '{' {
			return fmt.Errorf("%s 必须是对象", path)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return err
		}
		known := map[string]reflect.Type{}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name := strings.Split(field.Tag.Get("json"), ",")[0]
			if name != "" && name != "-" {
				known[name] = field.Type
			}
		}
		for name, value := range fields {
			fieldType, ok := known[name]
			if !ok {
				if strict || strings.HasPrefix(path, "gitCommitMessageModelSelection") {
					return fmt.Errorf("未知设置字段 %s.%s", path, name)
				}
				continue
			}
			child := name
			if path != "" {
				child = path + "." + name
			}
			if err := validateSettingsValue(value, fieldType, false, child); err != nil {
				return err
			}
		}
	case reflect.Map:
		if len(raw) == 0 || raw[0] != '{' {
			return fmt.Errorf("%s 必须是对象", path)
		}
		var values map[string]json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
		for name, value := range values {
			if err := validateSettingsValue(value, typ.Elem(), false, path+"."+name); err != nil {
				return err
			}
		}
	case reflect.Slice:
		if len(raw) == 0 || raw[0] != '[' {
			return fmt.Errorf("%s 必须是数组", path)
		}
		var values []json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
		for _, value := range values {
			if err := validateSettingsValue(value, typ.Elem(), false, path+"[]"); err != nil {
				return err
			}
		}
	default:
		if path == "gitCommitMessageModelSelection.options.reasoningLevel" {
			var level string
			if err := json.Unmarshal(raw, &level); err != nil || strings.TrimSpace(level) == "" {
				return fmt.Errorf("reasoningLevel 必须为非空字符串")
			}
		}
		value := reflect.New(typ).Interface()
		if err := json.Unmarshal(raw, value); err != nil {
			return fmt.Errorf("%s 类型无效: %w", path, err)
		}
	}
	return nil
}
