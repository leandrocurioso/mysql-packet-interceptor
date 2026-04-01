package observer

import (
	"log/slog"
	"os"
)

var Log *slog.Logger

func InitLogger() {
	opts := &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}
	Log = slog.New(slog.NewTextHandler(os.Stdout, opts))
}
