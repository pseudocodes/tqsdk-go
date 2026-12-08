// Command optionlevels 演示金融期权分档查询：取 ETF 或股指标的的最新价，查询未到期期权的实值、平值、虚值三档
// （对应 Python query_all_level_finance_options）。
//
//	TQ_AUTH_USER=... TQ_AUTH_PASS=... go run ./examples/v1alpha3/optionlevels -underlying SSE.510300 -class CALL -nearby 0,1
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/auth"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/market"
	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/model"
)

func init() {
	log.SetFlags(log.Lshortfile | log.LstdFlags)
}

func main() {
	underlying := flag.String("underlying", "SSE.510300", "标的：ETF 或股指（SSE.000300 / SSE.000852 / SSE.000016）")
	class := flag.String("class", "CALL", "CALL 或 PUT")
	nearby := flag.String("nearby", "0", "近月序号，逗号分隔；0 为最近到期。ETF 取 0..3，股指取 0..5")
	flag.Parse()
	var nearbys []int
	for _, s := range strings.Split(*nearby, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			log.Fatalf("nearby %q: %v", s, err)
		}
		nearbys = append(nearbys, n)
	}

	provider := auth.NewClient(os.Getenv("TQ_AUTH_USER"), os.Getenv("TQ_AUTH_PASS"))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	md, err := market.Dial(ctx, market.Config{Auth: provider})
	if err != nil {
		log.Fatal(err)
	}
	defer md.Close()

	// 以标的最新价划分档位；也可以换成开盘价、昨收等任意价格。
	quotes, err := md.SubscribeQuotes(ctx, *underlying)
	if err != nil {
		log.Fatal(err)
	}
	defer quotes.Close()
	var price float64
	for price == 0 {
		e, ok := <-quotes.C()
		if !ok {
			log.Fatal(quotes.Err())
		}
		if e.Valid.Has(model.QuoteLastPrice) && e.Quote.LastPrice > 0 {
			price = e.Quote.LastPrice
		}
	}

	levels, err := md.QueryAllLevelFinanceOptions(ctx, market.FinanceOptionLevelQuery{
		Underlying: *underlying, UnderlyingPrice: price, OptionClass: *class, Nearbys: nearbys,
	})
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("%s 最新价 %v，%s 期权：\n", *underlying, price, *class)
	log.Printf("实值 %d 个：%v\n", len(levels.InMoney), levels.InMoney)
	log.Printf("平值：%v\n", levels.AtMoney)
	log.Printf("虚值 %d 个：%v\n", len(levels.OutOfMoney), levels.OutOfMoney)
}
