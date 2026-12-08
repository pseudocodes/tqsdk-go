package core

import (
	"context"
	"fmt"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/auth"
)

// KQBroker 是快期模拟的 broker 名称。
const KQBroker = "快期模拟"

// KQConfig 声明一个快期模拟账户（对应 Python TqKq）：服务端模拟盘，资金、持仓、委托和成交保存在
// 天勤服务端，可在快期 APP / 专业版 / v2 / v3 查看。线上账号与密码由天勤平台身份（JWT sub）
// 与编号派生，无需填写：
//
//	主账户（Number=0）：账号 = 密码 = AuthID
//	辅账户（1..99）    ：账号 = AuthID+三位编号，密码 = "shinnytech"+三位编号，需要 tq_ma 功能权限
//
// 不检查、不添加期货账户授权列表；不支持远端风控设置与沪深股票报单。
type KQConfig struct {
	ID         string                                // 本地身份；为空时为 TQKQ（主账户）或 TQKQ007（辅账户 7）
	Number     int                                   // 0 为主账户，1..99 为辅账户
	URL        string                                // 覆盖交易服务地址
	Source     Source                                // 注入的连接（回放/测试）
	Redial     func(context.Context) (Source, error) // 注入连接断开后的重建函数；nil 表示不重连
	NewOrderID func() string                         // 报单未指定 ClientOrderID 时的生成器；nil 使用随机 ID
}

// Prepare 实现 AccountSpec：校验编号并登记 Pending 句柄；不登录、不拨号，线上身份在 Start 时绑定。
func (c KQConfig) Prepare(t *Trading) (*AccountHandle, error) {
	if c.Number < 0 || c.Number > 99 {
		return nil, invalid("kq account number %d out of range 0..99", c.Number)
	}
	if c.ID == "" {
		c.ID = "TQKQ"
		if c.Number > 0 {
			c.ID = fmt.Sprintf("TQKQ%03d", c.Number)
		}
	}
	cfg := AccountConfig{ID: c.ID, BrokerID: KQBroker, URL: c.URL, Source: c.Source, Redial: c.Redial, NewOrderID: c.NewOrderID}
	t.rt.mu.Lock()
	defer t.rt.mu.Unlock()
	return t.register(cfg, kqPolicy(c.Number))
}

// kqPolicy 是快期模拟与券商实盘的全部差异：
//   - 线上身份在 Start 时由平台身份派生（identity 为 nil）；
//   - 登录包只发 aid/bid/user_name/password（同 Python BaseOtg._send_login_pack）；
//   - 沪深 6 位现货代码在本地拒绝、不支持远端风控设置与结算单查询（同 Python api.py）；
//   - 同一编号在一个 Trading 内只能声明一次（即使本地 ID 不同，也连到同一个服务端账户）。
func kqPolicy(n int) accountPolicy {
	return accountPolicy{
		login:      kqLogin(n),
		checkOrder: kqCheckOrder,
		remoteRisk: fmt.Errorf("%w: 快期模拟账户不支持远端风控设置", ErrUnsupported),
		settlement: fmt.Errorf("%w: 快期模拟账户不支持查询结算单", ErrUnsupported),
		uniqueKey:  fmt.Sprintf("kq account number %d", n),
	}
}

// kqCheckOrder 同 Python insert_order：快期模拟暂不支持沪深现货（6 位代码）；8 位股票期权不受限。
func kqCheckOrder(exchange, instrument string) error {
	if (exchange == "SSE" || exchange == "SZSE") && len(instrument) == 6 {
		return fmt.Errorf("%w: 快期模拟暂不支持股票交易", ErrUnsupported)
	}
	return nil
}

// kqLogin 先取平台身份，再派生线上账号和密码，最后带回 AuthID 做交易授权（同 Python TqKq._update_otg_info）。
func kqLogin(n int) loginFunc {
	return func(ctx context.Context, p auth.Provider) (wireIdentity, auth.Access, error) {
		id, err := p.Authorize(ctx, auth.Request{Service: auth.Identity})
		switch {
		case err != nil:
			return wireIdentity{}, auth.Access{}, err
		case id.AuthID == "":
			return wireIdentity{}, auth.Access{}, invalid("kq account: auth provider returned no platform identity (support auth.Identity)")
		case n > 0 && !id.HasFeature("tq_ma"):
			return wireIdentity{}, auth.Access{}, fmt.Errorf("%w: 快期模拟辅账户需要 tq_ma 功能权限", ErrPermissionDenied)
		}
		w := kqIdentity(id.AuthID, n)
		acc, err := p.Authorize(ctx, auth.Request{Service: auth.Trade, Kind: auth.KQAccount,
			BrokerID: KQBroker, AccountID: w.user, AuthID: id.AuthID})
		return w, acc, err
	}
}

// kqIdentity 按 Python TqKq 规则派生线上账号和密码。
func kqIdentity(authID string, n int) wireIdentity {
	if n == 0 {
		return wireIdentity{user: authID, password: authID}
	}
	return wireIdentity{user: fmt.Sprintf("%s%03d", authID, n), password: fmt.Sprintf("shinnytech%03d", n)}
}
