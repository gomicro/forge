package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

type initTemplate struct {
	ID    string
	Name  string
	Forge string
	Match matchRule
}

type matchRule struct {
	pattern  *regexp.Regexp
	any      bool
	children []matchRule
}

func loadTemplate(path string) (*initTemplate, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading template: %w", err)
	}

	var data struct {
		Name  string    `yaml:"name"`
		Match yaml.Node `yaml:"match"`
		Forge string    `yaml:"forge"`
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	err = decoder.Decode(&data)
	if err != nil {
		return nil, fmt.Errorf("decoding template: %w", err)
	}

	var extra yaml.Node
	err = decoder.Decode(&extra)
	if !errors.Is(err, io.EOF) {
		if err == nil {
			return nil, errors.New("template must contain exactly one YAML document")
		}

		return nil, fmt.Errorf("decoding template: %w", err)
	}

	if strings.TrimSpace(data.Name) == "" || strings.TrimSpace(data.Forge) == "" {
		return nil, errors.New("template requires a name and a forge block")
	}

	rule, err := parseRule(&data.Match)
	if err != nil {
		return nil, fmt.Errorf("parsing match rules: %w", err)
	}

	return &initTemplate{
		ID:    strings.TrimSuffix(filepath.Base(path), ".tmpl"),
		Name:  data.Name,
		Forge: data.Forge,
		Match: rule,
	}, nil
}

func parseRule(node *yaml.Node) (matchRule, error) {
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag != "!!str" || node.Value == "" {
			return matchRule{}, errors.New("pattern must be a nonempty string")
		}

		pattern, err := regexp.Compile(node.Value)
		if err != nil {
			return matchRule{}, fmt.Errorf("compiling pattern %q: %w", node.Value, err)
		}

		return matchRule{pattern: pattern}, nil

	case yaml.SequenceNode:
		return parseRuleList(node, false)

	case yaml.MappingNode:
		if len(node.Content) != 2 || (node.Content[0].Value != "all" && node.Content[0].Value != "any") {
			return matchRule{}, errors.New("rule group must contain exactly one all or any key")
		}

		return parseRuleList(node.Content[1], node.Content[0].Value == "any")
	}

	return matchRule{}, errors.New("match must contain patterns or all/any groups")
}

func parseRuleList(node *yaml.Node, any bool) (matchRule, error) {
	if node.Kind != yaml.SequenceNode || len(node.Content) == 0 {
		return matchRule{}, errors.New("rule group must be a nonempty list")
	}

	rule := matchRule{any: any}
	for _, child := range node.Content {
		parsed, err := parseRule(child)
		if err != nil {
			return matchRule{}, fmt.Errorf("parsing group: %w", err)
		}

		rule.children = append(rule.children, parsed)
	}

	return rule, nil
}

func (r matchRule) matches(names []string) bool {
	if r.pattern != nil {
		for _, name := range names {
			if r.pattern.MatchString(name) {
				return true
			}
		}

		return false
	}

	for _, child := range r.children {
		matches := child.matches(names)
		if matches == r.any {
			return r.any
		}
	}

	return !r.any
}

func discoverTemplates(dir string) ([]*initTemplate, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading template directory: %w", err)
	}

	var templates []*initTemplate
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".tmpl") {
			continue
		}

		path := filepath.Join(dir, entry.Name())
		if entry.Name() == ".tmpl" {
			return nil, fmt.Errorf("invalid template filename %s: missing template ID", path)
		}

		tmpl, err := loadTemplate(path)
		if err != nil {
			return nil, fmt.Errorf("loading template %s: %w", path, err)
		}

		templates = append(templates, tmpl)
	}

	return templates, nil
}

func renderTemplate(tmpl *initTemplate, projectName string) ([]byte, error) {
	parsed, err := template.New(tmpl.ID).Delims("[[", "]]").Option("missingkey=error").Parse(tmpl.Forge)
	if err != nil {
		return nil, fmt.Errorf("parsing template: %w", err)
	}

	var output bytes.Buffer
	data := struct{ ProjectName string }{ProjectName: projectName}
	err = parsed.Execute(&output, data)
	if err != nil {
		return nil, fmt.Errorf("rendering template: %w", err)
	}

	return output.Bytes(), nil
}
