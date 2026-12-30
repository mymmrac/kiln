package kiln

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// GlobalContext context used to perform operations.
// Warning: Not safe to change concurrently.
var GlobalContext = context.Background()

// GlobalContextGraceful cancels GlobalContext on the first shutdown signal and exits on a second.
// Note: Automatically added by Kiln when script is created.
func GlobalContextGraceful() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	GlobalContext = ctx

	go func() {
		select {
		case <-ctx.Done():
			return
		case <-signals:
			cancel() // Graceful shutdown
		}

		<-signals  // Force shutdown
		os.Exit(2) //revive:disable:deep-exit
	}()
}
