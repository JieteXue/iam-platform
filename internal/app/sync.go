package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/JieteXue/iam-platform/internal/store"
)

// RunSync rebuilds the OpenFGA relation projection from IAM PostgreSQL. By
// default it prints the tuples (dry run); with write it sends them to OpenFGA.
func RunSync(ctx context.Context, write bool) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	rt, err := Load(ctx)
	if err != nil {
		return err
	}
	defer rt.Store.Close()
	st := rt.Store

	tuples, err := st.ExportTuples(ctx)
	if err != nil {
		return fmt.Errorf("export tuples: %w", err)
	}

	if !write {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		for _, t := range tuples {
			_ = enc.Encode(t)
		}
		log.Printf("dry run: %d tuples (pass -write to sync OpenFGA)", len(tuples))
		return nil
	}

	apiURL := os.Getenv("OPENFGA_API_URL")
	storeID := os.Getenv("OPENFGA_STORE_ID")
	modelID := os.Getenv("OPENFGA_MODEL_ID")
	if apiURL == "" || storeID == "" || modelID == "" {
		return fmt.Errorf("OPENFGA_API_URL, OPENFGA_STORE_ID and OPENFGA_MODEL_ID are required with -write")
	}
	if err := writeTuples(ctx, apiURL, storeID, modelID, tuples); err != nil {
		return fmt.Errorf("write tuples: %w", err)
	}
	log.Printf("wrote %d tuples to store %s", len(tuples), storeID)
	return nil
}

func writeTuples(ctx context.Context, apiURL, storeID, modelID string, tuples []store.Tuple) error {
	const batchSize = 100
	client := &http.Client{Timeout: 30 * time.Second}
	for start := 0; start < len(tuples); start += batchSize {
		end := start + batchSize
		if end > len(tuples) {
			end = len(tuples)
		}
		body := map[string]any{
			"authorization_model_id": modelID,
			"writes":                 map[string]any{"tuple_keys": tuples[start:end]},
		}
		raw, _ := json.Marshal(body)
		url := fmt.Sprintf("%s/stores/%s/write", apiURL, storeID)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		if resp.StatusCode >= 300 {
			var msg bytes.Buffer
			_, _ = msg.ReadFrom(resp.Body)
			resp.Body.Close()
			if strings.Contains(strings.ToLower(msg.String()), "already exists") {
				// Fall back to one-by-one writes so new tuples in the same batch
				// are still projected.
				for _, tuple := range tuples[start:end] {
					if err := writeOne(ctx, client, url, modelID, tuple); err != nil {
						return err
					}
				}
				continue
			}
			return fmt.Errorf("%s: %s", resp.Status, msg.String())
		}
		resp.Body.Close()
	}
	return nil
}

func writeOne(ctx context.Context, client *http.Client, url, modelID string, tuple store.Tuple) error {
	body := map[string]any{
		"authorization_model_id": modelID,
		"writes":                 map[string]any{"tuple_keys": []store.Tuple{tuple}},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		var msg bytes.Buffer
		_, _ = msg.ReadFrom(resp.Body)
		if strings.Contains(strings.ToLower(msg.String()), "already exists") {
			return nil
		}
		return fmt.Errorf("%s: %s", resp.Status, msg.String())
	}
	return nil
}
