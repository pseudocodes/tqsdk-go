// Command kq 演示快期模拟账户（对应 Python TqKq）：服务端模拟盘，资金、持仓、委托和成交保存在天勤服务端，
// 可在快期 APP / 专业版 / v2 / v3 查看。线上账号与密码由天勤账户自动派生，无需填写。
//
// 默认只读：等待账户同步完成，打印资金、持仓与当日成交。加 -order 时以对手价开 1 手并观察委托与成交。
//
//	TQ_AUTH_USER=... TQ_AUTH_PASS=... go run ./examples/v1alpha3/kq            # 主模拟账户
//	TQ_AUTH_USER=... TQ_AUTH_PASS=... go run ./examples/v1alpha3/kq -number 1  # 辅模拟账户 001（需要 tq_ma 权限）
//	TQ_AUTH_USER=... TQ_AUTH_PASS=... go run ./examples/v1alpha3/kq -order -symbol SHFE.rb2701
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/auth"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/core"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/model"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/tqapi"
)

func main() {
	number := flag.Int("number", 0, "模拟账户编号：0 为主账户，1..99 为辅账户")
	order := flag.Bool("order", false, "以对手价开 1 手（会改变快期模拟账户的持仓）")
	symbol := flag.String("symbol", "SHFE.rb2701", "下单合约（-order 时使用）")
	timeout := flag.Duration("timeout", time.Minute, "最长运行时间")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	cfg := tqapi.Config{
		Auth:    auth.NewClient(os.Getenv("TQ_AUTH_USER"), os.Getenv("TQ_AUTH_PASS")),
		Account: core.KQConfig{Number: *number},
	}
	if *order {
		cfg.Market = &core.MarketConfig{} // 下单需要对手价
	}
	api, err := tqapi.New(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer api.Close()
	account, err := api.Account()
	if err != nil {
		log.Fatal(err)
	}

	for account.State() != core.Ready { // 账户基线由 WaitUpdate 推进
		pulse, err := api.WaitUpdate(ctx)
		if err != nil {
			log.Fatal(err)
		}
		for _, n := range pulse.Notifies(account) {
			fmt.Println("通知:", n.Content)
		}
	}
	printAccount(account)
	if *order {
		if err := openOne(ctx, api, account, *symbol); err != nil {
			log.Fatal(err)
		}
		printAccount(account)
	}
}

func printAccount(a *core.AccountHandle) {
	if acc, ok := a.Account(); ok {
		fmt.Printf("[%s] 权益 %.2f 可用 %.2f 保证金 %.2f 浮动盈亏 %.2f\n", a.ID(), acc.Balance, acc.Available, acc.Margin, acc.FloatProfit)
	}
	for sym, p := range a.Positions() {
		if p.PosLong() != 0 || p.PosShort() != 0 {
			fmt.Printf("  持仓 %s 多 %d 空 %d 浮盈 %.2f\n", sym, p.PosLong(), p.PosShort(), p.FloatProfit)
		}
	}
	for id, t := range a.Trades() {
		fmt.Printf("  成交 %s %s.%s %s %s %d@%v\n", id, t.ExchangeID, t.InstrumentID, t.Direction, t.Offset, t.Volume, t.Price)
	}
}

// openOne 以卖一价买开 1 手，等待委托结束。
func openOne(ctx context.Context, api *tqapi.API, account *core.AccountHandle, symbol string) error {
	quote, err := api.Market.Quote(ctx, symbol)
	if err != nil {
		return err
	}
	var ref *core.OrderRef
	for {
		pulse, err := api.WaitUpdate(ctx)
		if err != nil {
			return err
		}
		for _, n := range pulse.Notifies(account) {
			fmt.Println("通知:", n.Content)
		}
		if ref == nil {
			q := quote.Snapshot()
			if q.State != core.Ready || !q.Valid.Has(model.QuoteAskPrice1) {
				continue
			}
			ref, err = account.Submit(ctx, core.OrderRequest{Symbol: symbol, Direction: model.DirectionBuy,
				Offset: model.OffsetOpen, Volume: 1, Price: core.LimitPrice(q.Value.AskPrice1)})
			if err != nil {
				return err
			}
			fmt.Printf("报单 %s 买开 1 手 @%v\n", ref.ID(), q.Value.AskPrice1)
			continue
		}
		if pulse.IsChanging(ref) {
			o, _, _ := ref.Snapshot()
			fmt.Printf("委托 %s 状态 %s 剩余 %d %s\n", o.OrderID, o.Status, o.VolumeLeft, o.LastMsg)
			if o.IsDead() {
				return nil
			}
		}
	}
}
