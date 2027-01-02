package mcpserver

import "testing"

func TestJWBToolGuards(t *testing.T) {
	checkToolErrors(t, []toolErrorCase{
		{"access_sjtu_jwb_form", map[string]any{"action": "submit"}, "action"},
		{"access_sjtu_jwb_form", map[string]any{"action": "open", "target": "https://example.org/"}, "InfoPlus"},
		{"inspect_sjtu_jwb_form", map[string]any{}, "access_sjtu_jwb_form"},
		{"preview_sjtu_jwb_form", map[string]any{"snapshot": "old"}, "inspect_sjtu_jwb_form"},
		{"fill_sjtu_jwb_form", map[string]any{"snapshot": "old", "values": []map[string]string{{"id": "f1", "value": "text"}}}, "inspect_sjtu_jwb_form"},
	})
}
