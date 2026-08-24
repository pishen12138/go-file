package main

import (
	"context"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dependencies := startup.SystemDependencies()
	dependencies.Version = buildinfo.String()
	if err := startup.Run(ctx, os.Args[1:], os.Environ(), dependencies); err != nil {
		log.New(os.Stderr, "", 0).Print(err)
		return 1
	}
	return 0
}
