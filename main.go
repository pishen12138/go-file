package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"go-file/internal/startup"
)

func main() {
	os.Exit(realMain())
}

func realMain() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := startup.Run(ctx, os.Args[1:], os.Environ(), startup.SystemDependencies()); err != nil {
		log.New(os.Stderr, "", 0).Print(err)
		return 1
	}
	return 0
}
