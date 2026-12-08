package core

import (
	"context"
	"strconv"
	"time"
)

// SettlementInfo 是一次结算单查询的结果（对应 Python TqApi.get_settlement_info）。
type SettlementInfo struct {
	// TradingDay 是请求的交易日（回包回显，YYYYMMDD）。结算单正文中的日期可能不同：
	// 实测对无结算单的交易日，券商会返回最近一份结算单。正文日期以 settlement.Parse 的结果为准。
	TradingDay string
	// Text 是服务器返回的结算单原文；该交易日没有结算单时为空串。可交给 settlement.Parse 解析。
	Text string
}

// SettlementInfoRequest 是结算单查询的票据；手动推进时由 WaitUpdate/Step 推进，后台 Run 时可 Wait。
type SettlementInfoRequest struct {
	a   *AccountHandle
	c   *queryCall
	day string
}

// RequestSettlementInfo 发送 qry_settlement_info 查询指定交易日（YYYYMMDD）的结算单，并登记票据。
// 只支持券商实盘账户；快期模拟、本地模拟与回测账户返回 ErrUnsupported。同一交易日最多一个在途查询。
// 查询不经过 CommandGuard，断线时以 ErrNotConnected 失败且不随重连重发。不设默认超时，
// 建议调用方用 context.WithTimeout（Python 为 30 秒）。主要用于非实时交易场景（同 Python 提示）。
func (a *AccountHandle) RequestSettlementInfo(ctx context.Context, tradingDay string) (*SettlementInfoRequest, error) {
	if err := a.pol.settlement; err != nil {
		return nil, err
	}
	day, err := settlementDay(tradingDay)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data := mustJSON(struct {
		Aid        string `json:"aid"`
		TradingDay int64  `json:"trading_day"`
	}{"qry_settlement_info", day})
	a.t.rt.mu.Lock()
	defer a.t.rt.mu.Unlock()
	if err := a.commandRoute(); err != nil {
		return nil, err
	}
	if _, ok := a.settleReqs[tradingDay]; ok {
		return nil, ErrRequestInProgress
	}
	q := &SettlementInfoRequest{a: a, c: newCall("settlement"), day: tradingDay}
	if err := a.route.send(data, nil); err != nil {
		return nil, err
	}
	a.settleReqs[tradingDay] = q
	return q, nil
}

// settlementDay 校验 YYYYMMDD 并转换为线上的整数形式。
func settlementDay(s string) (int64, error) {
	if len(s) != 8 {
		return 0, invalid("trading day %q must be YYYYMMDD", s)
	}
	if _, err := time.Parse("20060102", s); err != nil {
		return 0, invalid("trading day %q must be YYYYMMDD", s)
	}
	return strconv.ParseInt(s, 10, 64)
}

// settlementReply 安装一条 qry_settlement_info 回包；调用方持有写锁。没有对应票据的回包丢弃。
func (a *AccountHandle) settlementReply(day, text string, st Stamp) Applied {
	q := a.settleReqs[day]
	if q == nil {
		return Applied{}
	}
	delete(a.settleReqs, day)
	q.c.finish(SettlementInfo{TradingDay: day, Text: text}, nil)
	j := newTdJournal()
	j.settleDone = []string{q.c.id}
	return a.finish(j, st)
}

// ID 返回本地票据身份（不编码到线上）。
func (q *SettlementInfoRequest) ID() string { return q.c.id }

// TradingDay 返回请求的交易日。
func (q *SettlementInfoRequest) TradingDay() string { return q.day }

// Done 报告票据是否已终结。
func (q *SettlementInfoRequest) Done() bool {
	select {
	case <-q.c.done:
		return true
	default:
		return false
	}
}

// Result 返回查询结果；未终结时返回 ErrNotReady。
func (q *SettlementInfoRequest) Result() (SettlementInfo, error) {
	select {
	case <-q.c.done:
	default:
		return SettlementInfo{}, ErrNotReady
	}
	if q.c.err != nil {
		return SettlementInfo{}, q.c.err
	}
	return q.c.value.(SettlementInfo), nil
}

// Wait 等待票据终结；仅适用于后台 Run 推进的 Runtime。ctx 结束只终结本地等待。
func (q *SettlementInfoRequest) Wait(ctx context.Context) (SettlementInfo, error) {
	select {
	case <-q.c.done:
		return q.Result()
	case <-ctx.Done():
		q.Close()
		return SettlementInfo{}, ctx.Err()
	}
}

// Close 取消本地等待；已发送的查询不撤回，迟到的回包被丢弃。
func (q *SettlementInfoRequest) Close() error {
	q.a.t.rt.mu.Lock()
	defer q.a.t.rt.mu.Unlock()
	q.c.finish(nil, ErrClosed)
	if q.a.settleReqs[q.day] == q {
		delete(q.a.settleReqs, q.day)
	}
	return nil
}
