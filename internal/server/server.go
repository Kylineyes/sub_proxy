// Package server 提供 HTTP 接口。
package server

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"jmsproxy/internal/config"
	"jmsproxy/internal/encode"
	"jmsproxy/internal/mapping"
	"jmsproxy/internal/model"
	"jmsproxy/internal/plugin"
	"jmsproxy/internal/state"
)

const (
	// formatV2Ray 表示 v2ray 输出格式。
	formatV2Ray = "v2ray"
	// formatClash 表示 clash 输出格式。
	formatClash = "clash"
	// legacyFormatParam 是旧版客户端使用的输出格式参数名。
	// 仅作为 format 的兼容别名，其他判断一律使用规范化后的 formatValue。
	legacyFormatParam = "protocol"
	// enhanceQueryValue 表示 enhance_extra 开启值。
	enhanceQueryValue = "1"
)

// handler 承载 /ping 与 /nodes 的路由处理逻辑。
// 其中 newTable、now、encodeV2Ray、encodeClash 以函数字段暴露便于测试替换，
// 生产环境默认使用对应真实实现。
type handler struct {
	cfg        *config.Config
	store      state.Store
	subs       map[string]config.Subscription
	subPlugins map[string][]plugin.Plugin
	log        *slog.Logger

	newTable    func([]config.Mapping, time.Time) mapping.Table
	now         func() time.Time
	encodeV2Ray func([]*model.Node) (string, error)
	encodeClash func([]*model.Node, *model.ClashPolicy, map[string]string) (string, error)
}

// New 构建 HTTP 处理器。
func New(cfg *config.Config, store state.Store, plugins map[string]plugin.Plugin, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	subs := make(map[string]config.Subscription, len(cfg.Subscriptions))
	subPlugins := make(map[string][]plugin.Plugin, len(cfg.Subscriptions))
	for _, sub := range cfg.Subscriptions {
		subs[sub.Name] = sub
		chain := make([]plugin.Plugin, 0, len(sub.Plugins))
		for _, name := range sub.Plugins {
			if p, ok := plugins[name]; ok {
				chain = append(chain, p)
			}
		}
		subPlugins[sub.Name] = chain
	}
	h := &handler{
		cfg:         cfg,
		store:       store,
		subs:        subs,
		subPlugins:  subPlugins,
		log:         log,
		newTable:    mapping.New,
		now:         time.Now,
		encodeV2Ray: encode.V2Ray,
		encodeClash: encode.Clash,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/ping", h.handlePing)
	mux.HandleFunc("/nodes", h.handleNodes)
	return mux
}

// handlePing 仅接受 POST，返回固定 JSON；其他方法返回 405。
func (h *handler) handlePing(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"data":"pong"}`))
}

// handleNodes 按契约顺序处理订阅输出请求。
// 判定顺序：format 非法 404 → etag 缺失 400 → 映射未命中 404 → 状态缺失 404。
func (h *handler) handleNodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	formatValue := query.Get("format")
	// 兼容性代码：旧版请求通过 protocol 传输出格式；format 优先，protocol 仅作别名。
	if formatValue == "" {
		formatValue = query.Get(legacyFormatParam)
	}
	if formatValue != formatV2Ray && formatValue != formatClash {
		http.NotFound(w, r)
		return
	}
	etag := query.Get("etag")
	if etag == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	now := h.now()
	table := h.newTable(h.cfg.Mapping, now)
	subscriptionName, ok := table.CheckTag(etag, now)
	if !ok {
		http.NotFound(w, r)
		return
	}
	sub, ok := h.subs[subscriptionName]
	if !ok {
		http.NotFound(w, r)
		return
	}
	accessTag := sub.AccessTag
	format := model.Format(formatValue)
	snap, ok := h.store.Snapshot(accessTag, format)
	if !ok || snap == nil || len(snap.Nodes) == 0 {
		http.NotFound(w, r)
		return
	}
	if snap.PolicyErr != "" {
		h.log.Error("clash 策略冲突",
			slog.String("access_tag", accessTag),
			slog.String("error", snap.PolicyErr),
		)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	nodes := model.CloneNodes(snap.Nodes)
	var renames map[string]string
	if query.Get("enhance_extra") == enhanceQueryValue {
		nodes, renames = h.enhance(r.Context(), accessTag, nodes, snap.Usage, snap.Geo, now,
			h.subPlugins[sub.Name])
	}
	body, err := h.encodeNodes(formatValue, nodes, snap.Clash, renames)
	if err != nil {
		h.log.Error("编码订阅失败",
			slog.String("access_tag", accessTag),
			slog.String("format", formatValue),
			slog.String("error", err.Error()),
		)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(body))
}

// enhance 先生成用量提示节点，再依次执行插件链，使插件可对该节点二次改写。
// 单插件报错只记录日志并跳过，响应继续输出。
func (h *handler) enhance(ctx context.Context, accessTag string, nodes []*model.Node,
	usage *model.Usage, geo model.GeoTable, now time.Time, chain []plugin.Plugin) (
	[]*model.Node, map[string]string) {
	if usage != nil && len(nodes) > 0 {
		node := nodes[len(nodes)-1].Clone()
		if node != nil {
			node.Name = usageText(usage, now)
			node.MarkTraffic()
			nodes = append(nodes, node)
		}
	}
	session := plugin.NewSession(geo)
	pc := plugin.Context{EnhanceExtra: true, AccessTag: accessTag, Session: session}
	for _, p := range chain {
		out, err := p.Apply(ctx, pc, nodes)
		if err != nil {
			h.log.Warn("插件执行失败",
				slog.String("plugin", p.Name()),
				slog.String("access_tag", accessTag),
				slog.String("error", err.Error()),
			)
			continue
		}
		nodes = out
	}
	return nodes, session.Renames()
}

// encodeNodes 按协议选择编码器。
func (h *handler) encodeNodes(formatValue string, nodes []*model.Node,
	policy *model.ClashPolicy, renames map[string]string) (string, error) {
	if formatValue == formatClash {
		return h.encodeClash(nodes, policy, renames)
	}
	return h.encodeV2Ray(nodes)
}
