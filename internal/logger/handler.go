package logger

import (
	"context"
	"fmt"
	"io"
	"log/slog"
)

// LevelTrace 是自定义的低级别日志，低于 Debug。
const LevelTrace slog.Level = -8

// levelOff 表示关闭输出，取高于 Error 的阈值。
const levelOff slog.Level = 1 << 7

// parseLevel 将配置级别字符串映射为 slog 级别。
func parseLevel(name string) (slog.Level, error) {
	switch name {
	case "off":
		return levelOff, nil
	case "error":
		return slog.LevelError, nil
	case "warn":
		return slog.LevelWarn, nil
	case "info":
		return slog.LevelInfo, nil
	case "debug":
		return slog.LevelDebug, nil
	case "trace":
		return LevelTrace, nil
	default:
		return 0, fmt.Errorf("未知日志级别: %s", name)
	}
}

// dispatchHandler 将同一条日志同时分发到文件与终端两个 handler。
type dispatchHandler struct {
	terms []slog.Handler
	min   slog.Level
}

// newDispatchHandler 构建文件 JSON handler 与终端文本 handler。
func newDispatchHandler(level slog.Level, file, term io.Writer) *dispatchHandler {
	fileHandler := slog.NewJSONHandler(file, &slog.HandlerOptions{Level: level, AddSource: true})
	termHandler := slog.NewTextHandler(term, &slog.HandlerOptions{Level: level, AddSource: true})
	return &dispatchHandler{terms: []slog.Handler{fileHandler, termHandler}, min: level}
}

// Enabled 依据阈值判断该级别是否输出。
func (h *dispatchHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.min
}

// Handle 依次向启用的子 handler 分发同一条记录。
func (h *dispatchHandler) Handle(ctx context.Context, r slog.Record) error {
	var firstErr error
	for _, sub := range h.terms {
		if !sub.Enabled(ctx, r.Level) {
			continue
		}
		if err := sub.Handle(ctx, r.Clone()); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// WithAttrs 将附加字段同步下发给全部子 handler。
func (h *dispatchHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	next := make([]slog.Handler, 0, len(h.terms))
	for _, sub := range h.terms {
		next = append(next, sub.WithAttrs(attrs))
	}
	return &dispatchHandler{terms: next, min: h.min}
}

// WithGroup 将分组名同步下发给全部子 handler。
func (h *dispatchHandler) WithGroup(name string) slog.Handler {
	next := make([]slog.Handler, 0, len(h.terms))
	for _, sub := range h.terms {
		next = append(next, sub.WithGroup(name))
	}
	return &dispatchHandler{terms: next, min: h.min}
}
