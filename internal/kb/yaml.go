package kb

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"gopkg.in/yaml.v3"
)

type Bundle struct {
	Members  []map[string]any `yaml:"members"`
	Inventory []map[string]any `yaml:"inventory"`
	Events   []map[string]any `yaml:"events"`
	FAQ      []map[string]string `yaml:"faq"`
}

func ParseYAML(r io.Reader) (*Bundle, error) {
	var b Bundle
	dec := yaml.NewDecoder(r)
	if err := dec.Decode(&b); err != nil { return nil, err }
	return &b, nil
}

func DownloadYAML(url string) (*Bundle, error) {
	resp, err := http.Get(url)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	return ParseYAML(resp.Body)
}

func ToYAML(b *Bundle) (string, error) {
	buf := &bytes.Buffer{}
	enc := yaml.NewEncoder(buf)
	enc.SetIndent(2)
	if err := enc.Encode(b); err != nil { return "", err }
	return buf.String(), nil
}

func sl(s string) []string {
	if s == "" { return nil }
	a := strings.Split(s, ",")
	for i := range a { a[i] = strings.TrimSpace(a[i]) }
	return a
}
