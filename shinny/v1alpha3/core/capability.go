package core

import "maps"

// OTG 能力名（rtn_brokers.capabilities 的键）。
const (
	// CapabilitySHFEINECombination 表示支持上期所/能源中心组合套利指令（OrderRequest.OffsetLeg2）。
	CapabilitySHFEINECombination = "shfe_ine_combination"
	// CapabilitySHFEINEMarketOrder 表示支持上期所/能源中心带保护价的市价单。
	CapabilitySHFEINEMarketOrder = "shfe_ine_market_order"
)

// Capabilities 返回当前连接代次最近一次 rtn_brokers 给出的布尔能力副本（同 Python BaseOtg._otg_capabilities）。
// 尚未收到、重连后新的 rtn_brokers 尚未到达，或本地模拟账户，均返回空 map。
// 实测 rtn_brokers 先于登录回报到达，账户 Ready 时通常已可读，但协议未承诺这一顺序。
func (a *AccountHandle) Capabilities() map[string]bool {
	defer a.lock()()
	out := make(map[string]bool, len(a.caps))
	maps.Copy(out, a.caps)
	return out
}

// Capability 返回单项能力；known 为 false 表示当前代次尚未收到 rtn_brokers 或服务器未给出该项。
func (a *AccountHandle) Capability(name string) (value, known bool) {
	defer a.lock()()
	value, known = a.caps[name]
	return value, known
}
