package main

import (
	"context"
	"flag"
	"fmt"
	"strings"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

func runApply(args []string, dryRun bool) error {
	name := "apply"
	if dryRun {
		name = "plan"
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	c := addCommon(fs)
	file := fs.String("file", "", "manifest YAML/JSON path")
	fs.StringVar(file, "f", "", "alias for --file")
	fs.BoolVar(&dryRun, "dry-run", dryRun, "only read and report")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*file) == "" {
		return fmt.Errorf("usage: iamctl %s -f <manifest.yaml>", name)
	}
	manifest, err := iamctl.LoadManifest(*file)
	if err != nil {
		return err
	}
	cat, err := iamctl.Load(c.catalog)
	if err != nil {
		return err
	}
	client, err := c.client(true)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	applier := &iamctl.Applier{API: client, Cat: cat}
	steps, err := applier.Apply(ctx, manifest, dryRun)
	if c.jsonOut {
		_ = printJSON(map[string]any{"dry_run": dryRun, "steps": steps, "ok": err == nil})
	} else {
		counts := map[string]int{}
		for _, step := range steps {
			counts[step.Op]++
			line := fmt.Sprintf("%-7s %-16s %s", step.Op, step.Kind, step.Ref)
			if step.Detail != "" {
				line += "  (" + step.Detail + ")"
			}
			fmt.Println(line)
		}
		fmt.Printf("\n%d create, %d update, %d unchanged\n", counts["create"], counts["update"], counts["ok"])
		if dryRun {
			fmt.Println("dry run: nothing was changed")
		}
	}
	return err
}
