// Command iam-openfga-model writes the current authorization model to an existing store.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/JieteXue/iam-platform/internal/openfga"
)

func main() {
	api := flag.String("api", "http://127.0.0.1:18082", "OpenFGA API URL")
	storeID := flag.String("store", "", "OpenFGA store id")
	modelPath := flag.String("model", "authorization/openfga-model/model.json", "authorization model JSON")
	flag.Parse()
	if *storeID == "" {
		log.Fatal("-store is required")
	}
	raw, err := os.ReadFile(*modelPath)
	if err != nil {
		log.Fatalf("read model: %v", err)
	}
	var model json.RawMessage = raw
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	id, err := openfga.WriteModel(ctx, *api, *storeID, model, nil)
	if err != nil {
		log.Fatalf("write model: %v", err)
	}
	fmt.Println(id)
}
