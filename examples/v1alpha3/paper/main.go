// Command paper 演示实时行情下的模拟交易：默认使用本地 sim 账户撮合（paper trade），
// 也可用 -account 换成快期模拟账户；策略写法与回测、实盘相同（WaitUpdate → IsChanging → Snapshot / Submit）。
//
// 示例以对手价开多 1 手，持有 -hold 后以对手价平掉这 1 手，打印委托、成交与权益变化。
// 不在交易时段时委托会被拒绝（sim："下单失败, 不在可交易时间段内"，与 Python TqSim 一致）。
//
//	TQ_AUTH_USER=... TQ_AUTH_PASS=... go run ./examples/v1alpha3/paper -symbol SHFE.rb2701 -hold 10s
//	TQ_AUTH_USER=... TQ_AUTH_PASS=... go run ./examples/v1alpha3/paper -account kq -symbol SHFE.rb2701
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/auth"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/core"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/model"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/sim"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/tqapi"
)

func main() {
	symbol := flag.String("symbol", "SHFE.rb2701", "合约代码")
	hold := flag.Duration("hold", 10*time.Second, "开仓成交后的持有时长")
	accountName := flag.String("account", "sim", "账户：sim（本地模拟）、kq（快期模拟主账户）、kq1..kq99（辅账户）")
	timeout := flag.Duration("timeout", 2*time.Minute, "最长运行时间")
	flag.Parse()

	spec, err := accountSpec(*accountName)
	if err != nil {
		log.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	api, err := tqapi.New(ctx, tqapi.Config{
		Auth:    auth.NewClient(os.Getenv("TQ_AUTH_USER"), os.Getenv("TQ_AUTH_PASS")),
		Market:  &core.MarketConfig{},
		Account: spec,
	})
	if err != nil {
		log.Fatal(err)
	}
	defer api.Close()
	if err := run(ctx, api, *symbol, *hold); err != nil {
		log.Print(err)
	}
	if api.Paper == nil { // 快期模拟的日结由服务端完成，本地没有报告
		return
	}
	for _, r := range api.Paper.Reports() {
		for _, d := range r.Days {
			fmt.Printf("日结 %s 权益 %.2f 手续费 %.2f 成交 %d 笔\n", d.Date, d.Account.Balance, d.Account.Commission, len(d.Trades))
		}
	}
}

// accountSpec 把 -account 解析为账户声明。三类账户都是 core.AccountSpec 字面量，策略代码不随账户类型改变：
//
//	sim       本地模拟 sim.Config（对应 Python TqSim），由实时行情驱动撮合
//	kq        快期模拟主账户 core.KQConfig{}（TqKq），委托与成交保存在天勤服务端
//	kq1..kq99 快期模拟辅账户 core.KQConfig{Number: N}，需要 tq_ma 权限
//
// 券商实盘用 core.AccountConfig{BrokerID, UserName, Password} 声明；示例不提供，避免直接操作实盘资金。
func accountSpec(name string) (core.AccountSpec, error) {
	switch {
	case name == "sim":
		return sim.Config{InitBalance: 1_000_000}, nil
	case name == "kq":
		return core.KQConfig{}, nil
	case strings.HasPrefix(name, "kq"):
		n, err := strconv.Atoi(name[2:])
		if err != nil {
			return nil, fmt.Errorf("-account %q：快期模拟辅账户写作 kq1..kq99", name)
		}
		return core.KQConfig{Number: n}, nil // 编号范围在登记时校验
	}
	return nil, fmt.Errorf("-account %q：可选 sim、kq、kq1..kq99", name)
}

func run(ctx context.Context, api *tqapi.API, symbol string, hold time.Duration) error {
	account, err := api.Account()
	if err != nil {
		return err
	}
	// 账户在第一笔行情确定交易日后 Ready，因此先订阅行情。
	quote, err := api.Market.Quote(ctx, symbol)
	if err != nil {
		return err
	}
	accRef := account.AccountRef("")
	var order *core.OrderRef
	var opened int64      // 本次开仓成交的手数；只平这部分（快期模拟账户可能已有持仓）
	var closeAt time.Time // 开仓成交后计划平仓的时间
	closing, waiting := false, false
	for {
		pulse, err := api.WaitUpdate(ctx)
		if err != nil {
			return err
		}
		for _, n := range pulse.Notifies(account) {
			fmt.Println("通知:", n.Content)
		}
		if order != nil && pulse.IsChanging(order) {
			o, _, _ := order.Snapshot()
			fmt.Printf("委托 %s %s %s %d @ %.0f：%s %s\n", o.OrderID, o.Direction, o.Offset, o.VolumeOriginal, o.LimitPrice, o.Status, o.LastMsg)
		}
		if a, ok := account.Account(); ok && pulse.IsChanging(accRef, "balance") {
			fmt.Printf("%s 权益 %.2f 可用 %.2f 持仓盈亏 %.2f\n", quote.Snapshot().Value.Datetime, a.Balance, a.Available, a.PositionProfit)
		}

		q := quote.Snapshot()
		if account.State() != core.Ready || q.State != core.Ready {
			continue
		}
		if !q.Valid.Has(model.QuoteLastPrice) { // 收盘后到下一时段开盘前，行情可能没有有效价格
			if !waiting {
				fmt.Printf("%s 行情暂无有效价格，等待开盘\n", q.Value.Datetime)
				waiting = true
			}
			continue
		}
		// 对手价；非交易时段盘口为空时用最新价（sim 会以不在交易时段拒单）。
		ask, bid := q.Value.AskPrice1, q.Value.BidPrice1
		if !q.Valid.Has(model.QuoteAskPrice1) || !q.Valid.Has(model.QuoteBidPrice1) {
			ask, bid = q.Value.LastPrice, q.Value.LastPrice
		}
		if order != nil {
			if o, _, _ := order.Snapshot(); o.Status != model.OrderFinished {
				continue // 等待委托结束
			}
		}
		pos, _ := account.Position(symbol)
		switch {
		case order == nil: // 开仓
			order, err = account.Submit(ctx, core.OrderRequest{Symbol: symbol, Direction: model.DirectionBuy, Offset: model.OffsetOpen,
				Volume: 1, Price: core.LimitPrice(ask)})
		case closing: // 平仓委托已结束
			a, _ := account.Account()
			fmt.Printf("结束：平仓盈亏 %.2f 手续费 %.2f 权益 %.2f\n", a.CloseProfit, a.Commission, a.Balance)
			return nil
		case closeAt.IsZero():
			o, _, _ := order.Snapshot()
			if opened = o.VolumeOriginal - o.VolumeLeft; opened == 0 { // 开仓未成交（如不在交易时段）
				return nil
			}
			closeAt = time.Now().Add(hold)
			fmt.Printf("开仓成交 %d 手，%v 后平仓\n", opened, hold)
		case time.Now().After(closeAt):
			offset := model.OffsetClose // 上期所、上期能源区分平今与平昨；本次开的仓都是今仓
			if pos.PosLongToday >= opened {
				offset = model.OffsetCloseToday
			}
			order, err = account.Submit(ctx, core.OrderRequest{Symbol: symbol, Direction: model.DirectionSell, Offset: offset,
				Volume: opened, Price: core.LimitPrice(bid)})
			closing = true
		}
		if err != nil {
			return err
		}
	}
}
