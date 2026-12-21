package logger_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"jmsproxy/internal/config"
	"jmsproxy/internal/logger"
)

// buildCfg 构造单条日志配置，file_size 单位字节。
func buildCfg(dir, name, level string, count int, size int64) config.Log {
	return config.Log{Name: name, Path: dir, Level: level, FileCount: count, FileSize: size}
}

// readLog 读取日志文件内容，文件不存在时返回空串。
func readLog(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return ""
		}
		t.Fatalf("读取日志失败: %v", err)
	}
	return string(data)
}

// TestInitMissingDir 校验目录缺失时报错且不自动创建。
func TestInitMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not_exist")
	if _, err := logger.Init([]config.Log{buildCfg(dir, "default", "info", 2, 1<<20)}); err == nil {
		t.Fatal("目录缺失应返回错误")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("不应自动创建目录")
	}
}

// TestInitPathNotDir 校验路径为普通文件时报错。
func TestInitPathNotDir(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := logger.Init([]config.Log{buildCfg(file, "default", "info", 2, 1<<20)}); err == nil {
		t.Fatal("路径不是目录应返回错误")
	}
}

// TestLevelFiltering 校验 info 级别过滤掉 debug 输出。
func TestLevelFiltering(t *testing.T) {
	dir := t.TempDir()
	set, err := logger.Init([]config.Log{buildCfg(dir, "default", "info", 2, 10<<20)})
	if err != nil {
		t.Fatal(err)
	}
	log := set.Logger("default")
	log.Debug("调试消息")
	log.Info("信息消息")
	if err := set.Close(); err != nil {
		t.Fatal(err)
	}
	content := readLog(t, filepath.Join(dir, "default.log"))
	if !strings.Contains(content, "信息消息") {
		t.Fatalf("info 应写入, 实际: %s", content)
	}
	if strings.Contains(content, "调试消息") {
		t.Fatalf("debug 不应写入, 实际: %s", content)
	}
}

// TestFileJSONValid 校验文件每行为合法 JSON 且含 time/level/msg/source。
func TestFileJSONValid(t *testing.T) {
	dir := t.TempDir()
	set, err := logger.Init([]config.Log{buildCfg(dir, "default", "debug", 2, 10<<20)})
	if err != nil {
		t.Fatal(err)
	}
	set.Logger("default").Info("带字段", slog.String("k", "v"))
	if err := set.Close(); err != nil {
		t.Fatal(err)
	}
	content := strings.TrimSpace(readLog(t, filepath.Join(dir, "default.log")))
	lines := strings.Split(content, "\n")
	if len(lines) == 0 || content == "" {
		t.Fatal("日志文件为空")
	}
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("非法 JSON 行 %q: %v", line, err)
		}
		for _, key := range []string{"time", "level", "msg", "source"} {
			if _, ok := obj[key]; !ok {
				t.Fatalf("缺少字段 %s: %s", key, line)
			}
		}
	}
}

// TestTraceAndOff 校验 trace 自定义级别输出、off 关闭全部输出。
func TestTraceAndOff(t *testing.T) {
	dir := t.TempDir()
	set, err := logger.Init([]config.Log{buildCfg(dir, "default", "trace", 2, 10<<20)})
	if err != nil {
		t.Fatal(err)
	}
	log := set.Logger("default")
	log.Log(context.Background(), logger.LevelTrace, "追踪消息")
	if err := set.Close(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readLog(t, filepath.Join(dir, "default.log")), "追踪消息") {
		t.Fatal("trace 级别应输出")
	}

	offDir := t.TempDir()
	off, err := logger.Init([]config.Log{buildCfg(offDir, "default", "off", 2, 10<<20)})
	if err != nil {
		t.Fatal(err)
	}
	off.Logger("default").Error("不应出现")
	if err := off.Close(); err != nil {
		t.Fatal(err)
	}
	if content := readLog(t, filepath.Join(offDir, "default.log")); content != "" {
		t.Fatalf("off 不应输出, 实际: %s", content)
	}
}

// TestFileCountOneReuse 校验 file_count=1 时复用同一路径仍只保留一个当前文件。
func TestFileCountOneReuse(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 2; i++ {
		set, err := logger.Init([]config.Log{buildCfg(dir, "default", "info", 1, 10<<20)})
		if err != nil {
			t.Fatal(err)
		}
		set.Logger("default").Info("重复写入")
		if err := set.Close(); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "default.log" {
		t.Fatalf("应只保留 default.log, 实际: %v", entries)
	}
	content := readLog(t, filepath.Join(dir, "default.log"))
	if strings.Count(content, "重复写入") != 2 {
		t.Fatalf("复用路径应累计写入, 实际: %s", content)
	}
}

// TestLoggerFallback 校验未知名回退 default 或 slog.Default()。
func TestLoggerFallback(t *testing.T) {
	dir := t.TempDir()
	set, err := logger.Init([]config.Log{buildCfg(dir, "default", "info", 2, 1<<20)})
	if err != nil {
		t.Fatal(err)
	}
	defer set.Close()
	if set.Logger("missing") != set.Logger("default") {
		t.Fatal("未知名应回退 default")
	}

	noDefault := filepath.Join(t.TempDir(), "no_default")
	if err := os.Mkdir(noDefault, 0o755); err != nil {
		t.Fatal(err)
	}
	other, err := logger.Init([]config.Log{buildCfg(noDefault, "app", "info", 2, 1<<20)})
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if other.Logger("missing") != slog.Default() {
		t.Fatal("无 default 时应回退 slog.Default()")
	}
}
