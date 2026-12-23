// Package shared defines and validates the collector snapshot contract.
package shared

import (
	_ "embed"
	"encoding/json"
	"errors"
	"strconv"
	"sync"

	schema "github.com/santhosh-tekuri/jsonschema/v6"
)

//go:embed node-snapshot.schema.json
var spec []byte

var validator = sync.OnceValue(func() *schema.Schema {
	var doc any
	if err := json.Unmarshal(spec, &doc); err != nil {
		panic(err)
	}
	c := schema.NewCompiler()
	c.AssertFormat()
	if err := c.AddResource("urn:orbit:snapshot", doc); err != nil {
		panic(err)
	}
	return c.MustCompile("urn:orbit:snapshot")
})

func Validate(data []byte) error {
	var report map[string]any
	if err := json.Unmarshal(data, &report); err != nil {
		return err
	}
	return ValidateObject(report)
}

var ErrInvalid = errors.New("invalid snapshot")

func ValidateObject(report map[string]any) error {
	peers, _ := report["peers"].(map[string]any)
	items, _ := peers["items"].([]any)
	if len(items) > 1024 {
		return ErrInvalid
	}
	if err := validator().Validate(report); err != nil {
		return err
	}
	total, known := peers["total"].(float64)
	if peers["detail"] == "complete" && (!known || total != float64(len(items))) || known && total < float64(len(items)) {
		return ErrInvalid
	}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		p := item.(map[string]any)
		id := p["id"].(string)
		if seen[id] || !countsValid(p) {
			return ErrInvalid
		}
		seen[id] = true
	}
	if !countsValid(report["traffic"].(map[string]any)) {
		return ErrInvalid
	}
	return nil
}
func countsValid(p map[string]any) bool {
	for _, key := range []string{"rx_bytes", "tx_bytes"} {
		if raw, ok := p[key].(string); ok {
			if _, err := strconv.ParseUint(raw, 10, 64); err != nil {
				return false
			}
		}
	}
	return true
}
