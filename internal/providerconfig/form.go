package providerconfig

import (
	"fmt"
	"regexp"
	"strings"
)

var formFieldNamePattern = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_-]*(\\.[A-Za-z][A-Za-z0-9_-]*)*$")

type Form struct {
	Title       string      `yaml:"title" json:"title"`
	Description string      `yaml:"description,omitempty" json:"description,omitempty"`
	Fields      []FormField `yaml:"fields" json:"fields"`
}

type FormField struct {
	Name        string       `yaml:"name" json:"name"`
	Label       string       `yaml:"label" json:"label"`
	Type        string       `yaml:"type" json:"type"`
	Description string       `yaml:"description,omitempty" json:"description,omitempty"`
	Placeholder string       `yaml:"placeholder,omitempty" json:"placeholder,omitempty"`
	Required    bool         `yaml:"required,omitempty" json:"required,omitempty"`
	Default     any          `yaml:"default,omitempty" json:"default,omitempty"`
	Min         *float64     `yaml:"min,omitempty" json:"min,omitempty"`
	Max         *float64     `yaml:"max,omitempty" json:"max,omitempty"`
	Options     []FormOption `yaml:"options,omitempty" json:"options,omitempty"`
	Source      *FormSource  `yaml:"source,omitempty" json:"source,omitempty"`
}

type FormOption struct {
	Label string `yaml:"label" json:"label"`
	Value any    `yaml:"value" json:"value"`
}

type FormSource struct {
	Type         string            `yaml:"type" json:"type"`
	Operation    string            `yaml:"operation,omitempty" json:"operation,omitempty"`
	DependsOn    string            `yaml:"depends_on,omitempty" json:"depends_on,omitempty"`
	ResponsePath string            `yaml:"response_path,omitempty" json:"response_path,omitempty"`
	LabelPath    string            `yaml:"label_path,omitempty" json:"label_path,omitempty"`
	ValuePath    string            `yaml:"value_path,omitempty" json:"value_path,omitempty"`
	InputMapping map[string]string `yaml:"input_mapping,omitempty" json:"input_mapping,omitempty"`
}

func (f Form) Validate() error {
	if strings.TrimSpace(f.Title) == "" { return fmt.Errorf("title is required") }
	if len(f.Fields) == 0 { return fmt.Errorf("fields must not be empty") }
	seen := make(map[string]bool, len(f.Fields))
	for i, field := range f.Fields {
		prefix := fmt.Sprintf("fields[%d]", i)
		if !formFieldNamePattern.MatchString(field.Name) { return fmt.Errorf("%s.name is invalid", prefix) }
		if seen[field.Name] { return fmt.Errorf("%s.name %q is duplicated", prefix, field.Name) }
		seen[field.Name] = true
		if strings.TrimSpace(field.Label) == "" { return fmt.Errorf("%s.label is required", prefix) }
		switch field.Type {
		case "text", "textarea", "number", "integer", "boolean", "select":
		default: return fmt.Errorf("%s.type is unsupported", prefix)
		}
		if field.Min != nil && field.Max != nil && *field.Min > *field.Max { return fmt.Errorf("%s.min must not exceed max", prefix) }
		if field.Type == "select" {
			if field.Source == nil && len(field.Options) == 0 { return fmt.Errorf("%s select requires options or source", prefix) }
			if field.Source != nil {
				switch field.Source.Type {
				case "static":
					if len(field.Options) == 0 { return fmt.Errorf("%s static source requires options", prefix) }
				case "discover":
					if strings.TrimSpace(field.Source.Operation) == "" || strings.TrimSpace(field.Source.ResponsePath) == "" || strings.TrimSpace(field.Source.LabelPath) == "" || strings.TrimSpace(field.Source.ValuePath) == "" {
						return fmt.Errorf("%s discover source requires operation, response_path, label_path, and value_path", prefix)
					}
				case "dependency":
					if strings.TrimSpace(field.Source.Operation) == "" || strings.TrimSpace(field.Source.DependsOn) == "" || strings.TrimSpace(field.Source.ResponsePath) == "" || strings.TrimSpace(field.Source.LabelPath) == "" || strings.TrimSpace(field.Source.ValuePath) == "" {
						return fmt.Errorf("%s dependency source requires operation, depends_on, response_path, label_path, and value_path", prefix)
					}
				default: return fmt.Errorf("%s source.type must be static, discover, or dependency", prefix)
				}
			}
		} else if field.Source != nil || len(field.Options) > 0 {
			return fmt.Errorf("%s options/source are only valid for select fields", prefix)
		}
		for optionIndex, option := range field.Options {
			if strings.TrimSpace(option.Label) == "" || option.Value == nil { return fmt.Errorf("%s.options[%d] requires label and value", prefix, optionIndex) }
		}
	}
	for i, field := range f.Fields {
		if field.Source != nil && field.Source.Type == "dependency" && !seen[field.Source.DependsOn] {
			return fmt.Errorf("fields[%d].source.depends_on references unknown field %q", i, field.Source.DependsOn)
		}
	}
	return nil
}
