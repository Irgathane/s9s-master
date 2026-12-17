package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
)

// LogFile returns the path to the s9s desktop log, next to hosts.toml.
func LogFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "s9s-desktop.log")
	}
	return filepath.Join(home, ".config", "s9s", "s9s-desktop.log")
}

// setupLogging writes timestamped debug logs to both the log file and stderr.
// Returns the logger and the file path (empty if the file could not be opened).
func setupLogging() (*slog.Logger, string) {
	path := LogFile()
	writers := []io.Writer{os.Stderr}

	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			if f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				writers = append(writers, f)
			}
		}
	}

	logger := slog.New(slog.NewTextHandler(io.MultiWriter(writers...), &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	slog.SetDefault(logger)
	return logger, path
}

func logStartup(logger *slog.Logger, configPath string) {
	logger.Info("s9s-desktop starting",
		"config", configPath,
		"logFile", LogFile(),
		"pid", os.Getpid(),
	)
}

func logEvent(logger *slog.Logger, msg string, args ...any) {
	logger.Debug(msg, args...)
}

func logError(logger *slog.Logger, msg string, err error, args ...any) {
	if err != nil {
		logger.Error(msg, append(args, "err", err.Error())...)
	} else {
		logger.Error(msg, args...)
	}
}

func logPanic(where string) {
	if r := recover(); r != nil {
		slog.Error("panic recovered", "where", where, "panic", fmt.Sprint(r))
		panic(r)
	}
}
