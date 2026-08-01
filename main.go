package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"go-file/internal/buildinfo"
	"go-file/internal/startup"
)

func main() {
	os.Exit(realMain())
}

func realMain() int {
	if err := buildinfo.Validate(); err != nil {
		log.New(os.Stderr, "", 0).Printf("invalid build metadata: %v", err)
		return 1
	}
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Fprintln(os.Stdout, buildinfo.String())
		return 0
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := startup.Run(ctx, os.Args[1:], os.Environ(), startup.SystemDependencies()); err != nil {
		log.New(os.Stderr, "", 0).Print(err)
		return 1
	}
	return 0
}
