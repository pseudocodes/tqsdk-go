package core

import (
	"context"
	"fmt"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/auth"
)

// accountPolicy 汇集一类账户与通用交易链路不同的全部行为，在 Prepare 时由账户声明填写。
// Start、loginPack、Submit、RequestRemoteRiskRule、register 只读取这些字段，不判断账户类型；
// 新增账户类型（如 TqKqStock、直连 OTG）只需提供一份策略，不改通用代码。
type accountPolicy struct {
	// login 在 Runtime 锁外取得线上身份与交易授权；nil 表示本地账户（不鉴权、不拨号）。
	login loginFunc
	// identity 是登记时即可确定的线上身份；nil 表示在 Start 时由 login 绑定（启动失败回滚，
	// 注入的 Redial 也先重新 login 并核对身份）。
	identity *wireIdentity
	// clientInfo 为 true 时登录包携带穿透式监管信息（MAC / AppID / SystemInfo）。
	clientInfo bool
	// checkOrder 在报单编码时做账户类型专属的本地校验；nil 表示无额外限制。
	checkOrder func(exchange, instrument string) error
	// remoteRisk 非 nil 表示不支持远端风控设置，RequestRemoteRiskRule 返回该错误。
	remoteRisk error
	// settlement 非 nil 表示不支持查询结算单，RequestSettlementInfo 返回该错误。
	settlement error
	// uniqueKey 非空时，同一 Trading 内不能有两个账户使用相同的键（本地 ID 之外的唯一性）。
	uniqueKey string
}

// lateIdentity 报告线上身份是否在 Start 时才绑定。
func (p *accountPolicy) lateIdentity() bool { return p.identity == nil }

// wireIdentity 是交易报文中的线上身份：req_login 的账号/密码、trade.<user> 回报键、命令的 user_id。
// 一经写入不再修改；按凭证对待，不记录日志。
type wireIdentity struct{ user, password string }

// loginFunc 在 Runtime 锁外取得线上身份与交易授权（网关地址、Header、Features）。
type loginFunc func(ctx context.Context, p auth.Provider) (wireIdentity, auth.Access, error)

// brokerPolicy 是券商实盘账户（Python TqAccount）：账号密码由用户提供，交易授权确保账户在授权列表中。
func brokerPolicy(cfg AccountConfig) accountPolicy {
	w := wireIdentity{cfg.UserName, cfg.Password}
	return accountPolicy{
		identity:   &w,
		clientInfo: true,
		login: func(ctx context.Context, p auth.Provider) (wireIdentity, auth.Access, error) {
			acc, err := p.Authorize(ctx, auth.Request{Service: auth.Trade, BrokerID: cfg.BrokerID, AccountID: cfg.UserName})
			return w, acc, err
		},
	}
}

// localPolicy 是由本地后端（模拟撮合）驱动的账户：以本地 ID 作为交易报文的用户键。
func localPolicy(id string) accountPolicy {
	return accountPolicy{identity: &wireIdentity{user: id},
		settlement: fmt.Errorf("%w: 本地模拟不支持查询结算单", ErrUnsupported)}
}
