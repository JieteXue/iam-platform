package openfga

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteAndCheck(t *testing.T) {
	var writes, deletes []Tuple
	mux := http.NewServeMux()
	mux.HandleFunc("/stores/s/write", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Writes struct {
				TupleKeys []Tuple `json:"tuple_keys"`
			} `json:"writes"`
			Deletes struct {
				TupleKeys []Tuple `json:"tuple_keys"`
			} `json:"deletes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		writes = body.Writes.TupleKeys
		deletes = body.Deletes.TupleKeys
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/stores/s/check", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"allowed": true})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := New(srv.URL, "s", "m", srv.Client())
	add := Tuple{User: "user:u", Relation: "member", Object: "group:g"}
	remove := Tuple{User: "user:u", Relation: "member", Object: "group:g2"}
	if err := c.Write(context.Background(), []Tuple{add}, []Tuple{remove}); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 1 || writes[0] != add || len(deletes) != 1 || deletes[0] != remove {
		t.Fatalf("unexpected tuples: writes=%+v deletes=%+v", writes, deletes)
	}
	ok, err := c.Check(context.Background(), "user:u", "assignee", "role:teaching_admin")
	if err != nil || !ok {
		t.Fatalf("check: ok=%v err=%v", ok, err)
	}
}

func TestDuplicateWriteIsBenign(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"validation_error","message":"cannot write a tuple which already exists"}`))
	}))
	defer srv.Close()
	c := New(srv.URL, "s", "m", srv.Client())
	if err := c.Write(context.Background(), []Tuple{{User: "user:u", Relation: "member", Object: "group:g"}}, nil); err != nil {
		t.Fatalf("duplicate should be ignored: %v", err)
	}
}

func TestCreateStoreAndModel(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/stores", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "store-1"})
	})
	mux.HandleFunc("/stores/store-1/authorization-models", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"authorization_model_id": "model-1"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	id, err := CreateStore(context.Background(), srv.URL, "iam", srv.Client())
	if err != nil || id != "store-1" {
		t.Fatalf("create store: id=%q err=%v", id, err)
	}
	modelID, err := WriteModel(context.Background(), srv.URL, id, json.RawMessage(`{"schema_version":"1.1","type_definitions":[]}`), srv.Client())
	if err != nil || modelID != "model-1" {
		t.Fatalf("write model: id=%q err=%v", modelID, err)
	}
}
