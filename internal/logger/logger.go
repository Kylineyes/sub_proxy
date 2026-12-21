// Package logger 提供按名称隔离的多实例日志，支持文件 JSON 与终端文本双写。
package logger

import (
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"

	"gopkg.in/natefinch/lumberjack.v2"

	"jmsproxy/internal/config"
)

// Set 保存全部日志实例及其可关闭的写入器。
type Set struct {
	// loggers 按名称索引的日志实例。
	loggers map[string]*slog.Logger
	// closers 需要在关闭时释放的写入器。
	closers []io.Closer
	// defaultLogger 名为 default 的实例，供未知名回退。
	defaultLogger *slog.Logger
}

// entry 描述单个实例的创建结果。
type entry struct {
	logger *slog.Logger
	closer io.Closer
}

// Init 按配置逐项初始化日志实例。
// 目录必须已存在且为目录，程序不自动创建；任一项失败即返回错误。
// 每个配置项创建独立 slog.Logger，仅 default 实例注册为全局默认。
func Init(cfgs []config.Log) (*Set, error) {
	for _, cfg := range cfgs {
		if err := checkDir(cfg.Path); err != nil {
			return nil, err
		}
	}
	set := &Set{loggers: make(map[string]*slog.Logger, len(cfgs))}
	for _, cfg := range cfgs {
		item, err := newEntry(cfg)
		if err != nil {
			_ = set.Close()
			return nil, err
		}
		set.loggers[cfg.Name] = item.logger
		set.closers = append(set.closers, item.closer)
		if cfg.Name == "default" {
			set.defaultLogger = item.logger
			slog.SetDefault(item.logger)
		}
	}
	return set, nil
}

// checkDir 校验日志目录必须已存在且为目录。
func checkDir(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("日志目录不可用 %s: %w", path, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("日志路径不是目录: %s", path)
	}
	return nil
}

// newEntry 依据单个配置创建同时写文件与终端的日志实例。
func newEntry(cfg config.Log) (entry, error) {
	level, err := parseLevel(cfg.Level)
	if err != nil {
		return entry{}, err
	}
	writer := &lumberjack.Logger{
		Filename:   filepath.Join(cfg.Path, cfg.Name+".log"),
		MaxSize:    maxSizeMB(cfg.FileSize),
		MaxBackups: cfg.FileCount - 1,
		MaxAge:     0,
		Compress:   false,
	}
	handler := newDispatchHandler(level, writer, os.Stderr)
	return entry{logger: slog.New(handler), closer: writer}, nil
}

// maxSizeMB 将字节数向上取整换算为 MiB，且不小于 1。
func maxSizeMB(bytes int64) int {
	mb := int(math.Ceil(float64(bytes) / (1024 * 1024)))
	if mb < 1 {
		return 1
	}
	return mb
}

// Logger 按名称取回日志实例，未知名回退 default 或 slog.Default()。
func (s *Set) Logger(name string) *slog.Logger {
	if s != nil {
		if l, ok := s.loggers[name]; ok {
			return l
		}
		if s.defaultLogger != nil {
			return s.defaultLogger
		}
	}
	return slog.Default()
}

// Close 关闭全部写入器。
func (s *Set) Close() error {
	if s == nil {
		return nil
	}
	var firstErr error
	for _, c := range s.closers {
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	s.closers = nil
	return firstErr
}
