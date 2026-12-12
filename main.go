package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/mymmrac/kiln/pkg/version"
)

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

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

	viper.AutomaticEnv()
	viper.SetEnvPrefix("KILN")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))

	rootCmd := &cobra.Command{
		Use: "kiln",
		Version: fmt.Sprintf("%s (%s %s), built at %s",
			version.Version(), version.Revision(), version.Modified(), version.BuildTime(),
		),
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			runCtx := cmd.Context()

			if len(args) == 0 {
				return cmd.Usage()
			}

			return run(runCtx, args)
		},
	}

	if err := viper.BindPFlags(rootCmd.Flags()); err != nil {
		slog.ErrorContext(ctx, "Bind flags", "error", err)
		//nolint:gocritic
		//revive:disable:deep-exit
		os.Exit(1)
	}

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exitErr.ExitCode()) //revive:disable:deep-exit
		}
		os.Exit(1) //revive:disable:deep-exit
	}
}

func run(ctx context.Context, args []string) error {
	slog.Info("Running Kiln...")
	_, _ = ctx, args
	return nil
}
