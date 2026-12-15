package main

import (
	"fmt"
	"os"

	laravel "go.laravel.com"

	"app/bootstrap"
)

func main() {
	_, dotEnvErr := os.Stat(".env")
	hasDotEnv := dotEnvErr == nil

	mode, err := bootstrap.ParseLaunchArgs(os.Args[1:], hasDotEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ottomap: %v\n", err)
		os.Exit(2)
	}

	if mode.Standalone {
		if err := bootstrap.RunStandalone(mode); err != nil {
			fmt.Fprintf(os.Stderr, "ottomap: %v\n", err)
			os.Exit(1)
		}
		return
	}

	cleanup, err := bootstrap.EnsureCLIEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ottomap: %v\n", err)
		os.Exit(1)
	}
	defer cleanup()

	laravel.Run(bootstrap.Options())
}
