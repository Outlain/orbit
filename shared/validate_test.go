package shared

import (
	"encoding/json"
	"testing"
)

func TestContract(t *testing.T) {
	var examples struct{ Examples []json.RawMessage }
	if err := json.Unmarshal(spec, &examples); err != nil || len(examples.Examples) != 3 {
		t.Fatal("missing examples")
	}
	for _, data := range examples.Examples {
		if err := Validate(data); err != nil {
			t.Fatal(err)
		}
	}
	if Validate([]byte("{}")) == nil {
		t.Fatal("accepted empty report")
	}
}
