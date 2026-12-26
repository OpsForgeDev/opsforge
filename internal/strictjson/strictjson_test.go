package strictjson

import "testing"

func TestStrict(t *testing.T) {
	type doc struct {
		Path string `json:"path"`
	}
	var d doc
	if err := Unmarshal([]byte(`{"path":"a"}`), &d); err != nil || d.Path != "a" {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"path":"a","x":1}`, `{"path":"a","path":"b"}`, `{"Path":"a"}`,
		`{"path":"a"}{}`, "{\"path\":\"\xff\"}", `{"path":1}`, ``,
	} {
		var d doc
		if err := Unmarshal([]byte(bad), &d); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
