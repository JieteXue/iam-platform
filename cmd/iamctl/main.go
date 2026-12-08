// Command iamctl executes entries of the administrator command catalog
// (internal/iamctl/catalog.json) with validation, safety guards and read-back.
//
//	iamctl commands --audience platform
//	iamctl describe group.member.add
//	iamctl call group.member.add --param id=<gid> --set user_id=<uid>
//	iamctl call platform.create --body '{"code":"x","name":"X","owner_user_ids":["<uid>"]}'
//	iamctl whoami
//	iamctl doctor

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/JieteXue/iam-platform/internal/iamctl"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "commands", "list":
		err = runCommands(args)
	case "catalog":
		err = runCatalog(args)
	case "batch":
		err = runBatch(args)
	case "integrations":
		err = runIntegrations(args)
	case "do":
		err = runDo(args)
	case "describe":
		err = runDescribe(args)
	case "call":
		err = runCall(args)
	case "plan":
		err = runApply(args, true)
	case "apply":
		err = runApply(args, false)
	case "me":
		err = runMe(args)
	case "token":
		err = runToken(args)
	case "github":
		err = runGitHub(args)
	case "whoami":
		err = runWhoami(args)
	case "doctor":
		err = runDoctor(args)
	case "version":
		fmt.Println("iamctl", version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		usage()
		os.Exit(1)
	}
	if err != nil {
		var statusErr *iamctl.StatusError
		switch {
		case errors.As(err, &statusErr):
			fmt.Fprintf(os.Stderr, "✗ %v\n", statusErr)
			if statusErr.Status >= 500 {
				os.Exit(3)
			}
			os.Exit(2)
		default:
			fmt.Fprintf(os.Stderr, "✗ %v\n", err)
			os.Exit(1)
		}
	}
}
