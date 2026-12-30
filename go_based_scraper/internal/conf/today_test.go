package conf

import "testing"

func TestHasUsableContentIgnoresNil(t *testing.T) {
	if HasUsableContent(map[string]any{"date_start": nil, "date_end": nil, "abstract_deadline": nil}) {
		t.Error("a record with every date missing has no usable content")
	}
}
