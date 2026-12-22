# 编码规则

## 输入格式探测

- 正文整体可 base64 解码，且解码后逐行均为 URI：判为 v2ray。
- 正文含顶层 `proxies:` 键：判为 clash。
- 探测由 adapter 在解析阶段完成，配置中不声明格式。

## 通用输出约定

- 两种输出均为 `text/plain` 正文。
- 未出现的可选字段不输出；`Raw` 中与规范字段同名的键以规范字段为准。
- `Geo` 仅用于展示名生成，不进入 v2ray 链接或 clash 代理字段。

## v2ray 编码

- 整体输出标准 base64，含 `=` 填充；解码后为逐行 URI，行间以换行分隔。
- ss 节点：`ss://` 加无填充 base64 的 `method:password`，再接 `@server:port`，
  最后以 `#` 连接 fragment，fragment 原样保留不做额外编码。
- vless 节点：按固定参数顺序输出，未知参数按参数名字典序追加；
  参数名与参数值均做百分号编码。

## clash 编码

- 输出 `proxies` 列表。
- 上游存在 `proxy-groups` 时原样保留，组内 `proxies` 引用按本次改名映射替换并去重；
  未知组字段通过 `Extra` 透传。
- 上游存在 `rules` 时保留；无规则时追加 `MATCH,<首个组名>`。
- 上游完全没有代理组时，回退为单一名为 `PROXY` 的 `select` 组与 `MATCH,PROXY` 规则。
- 来自 clash 源的节点按 `raw` 回写原始代理字段，规范字段优先覆盖同名键。

## clash 策略合并

- 组按名称合并：同名组的 `proxies` 取并集去重，类型与其余字段保留首个非空值。
- 规则按来源顺序去重；非 `MATCH` 规则保持顺序。
- `MATCH` 是兜底规则，只允许一种目标；相同目标去重后置于末尾，不同目标视为冲突并返回错误。

## clash 源合并去重

- 同名同址：丢弃后出现的一条。
- 同名且一条为域名、一条为 IP：保留 IP 那条。
- 同名同类型但地址不同：后出现者追加序号后缀以区分。

## 字段取值映射

- `Protocol` 取 `ss` 或 `vless`；`Server` 为地址字符串，`Port` 为 16 位端口。
- 凭证字段 `Cipher`、`Password`、`UUID` 均为指针，缺失时不输出。
- `Transport.Type`、`Transport.Header`、`TLS.Enabled`、`TLS.SNI`、`TLS.Fingerprint`、
  `TLS.Reality`、`Flow`、`UDP` 均为可选字段，未赋值则不输出。

## 编码验收基线

- 以 `testdata/` 中的脱敏样本做往返比对，覆盖 ss 无填充 base64 与 vless 参数序两类
  字节级差异；样本中的凭证一律替换为占位值。
