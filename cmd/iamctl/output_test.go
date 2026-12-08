package main

import (
	"encoding/json"
	"testing"
)

func TestSplitKeys(t *testing.T) {
	if got := splitKeys(" id, code , name "); len(got) != 3 || got[0] != "id" || got[2] != "name" {
		t.Fatalf("unexpected keys %v", got)
	}
	if splitKeys("   ") != nil {
		t.Fatal("blank should be nil")
	}
}

func TestProjectList(t *testing.T) {
	raw := []byte(`{"items":[{"id":"1","code":"a","secret":"x"},{"id":"2","code":"b"}],"total":2}`)
	out := project(raw, []string{"id", "code"})
	var got struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(got.Items) != 2 || got.Items[0]["secret"] != nil || got.Items[1]["code"] != "b" {
		t.Fatalf("projection wrong: %s", out)
	}
}

func TestProjectObject(t *testing.T) {
	raw := []byte(`{"id":"1","name":"n","extra":"x"}`)
	out := project(raw, []string{"id", "name"})
	var got map[string]any
	_ = json.Unmarshal(out, &got)
	if len(got) != 2 || got["extra"] != nil {
		t.Fatalf("projection wrong: %s", out)
	}
}
