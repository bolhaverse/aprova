package core

import (
	"reflect"
	"strings"
	"testing"

	"gitlab.gutocarvalho.net/open/base/goweb/lookup"
	"go.yaml.in/yaml/v4"
)

// The contract names exactly the fields the API sends: one added to the code alone would be
// invisible to whoever reads /api-docs, as the origin of a request once was.
func TestAPISchemasMatchTheFields(t *testing.T) {
	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]any `yaml:"properties"`
			} `yaml:"schemas"`
		} `yaml:"components"`
	}
	if err := yaml.Unmarshal(openapiDoc, &doc); err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]any{
		"Item": itemView{}, "Request": requestView{}, "Origin": lookup.Origin{},
		"Reputation": lookup.Rep{}, "Hit": lookup.Hit{}, "Breach": lookup.Breach{}, "Domain": lookup.Domain{},
	} {
		props := doc.Components.Schemas[name].Properties
		sent := map[string]bool{}
		for _, f := range reflect.VisibleFields(reflect.TypeOf(v)) {
			tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if tag == "" || tag == "-" {
				continue
			}
			sent[tag] = true
			if _, ok := props[tag]; !ok {
				t.Errorf("%s: the document lacks %q", name, tag)
			}
		}
		for p := range props {
			if !sent[p] {
				t.Errorf("%s: the document has %q, which is never sent", name, p)
			}
		}
	}
}
