package core

import (
	"encoding/json/jsontext"
	"fmt"
	"strconv"

	"github.com/pseudocodes/tqsdk-go/shinny/v1alpha3/model"
)

type tdKind uint8

const (
	tdAccount tdKind = iota + 1
	tdPosition
	tdOrder
	tdTrade
	tdNotify
	tdRiskRule
	tdRiskData
	tdSession    // session.trading_day / session.user_id
	tdTradingDay // trade.<user>.trading_day
	tdMoreData   // trade_more_data
	tdPositionReady
)

// tdOp 是交易 envelope 中的一个有序操作；控制操作与业务操作保持原始顺序。
type tdOp struct {
	kind tdKind
	key  string
	del  bool
	b    bool
	s    string // 交易日 / session.user_id
	s2   string // session.trading_day
	p    any    // *patch[...]
}

type tdBatch struct {
	ops []tdOp
}

// decodeTrading 解码一帧交易报文；只接受本账户（trade.<UserName>）的数据。
// 除 rtn_data 外还处理 rtn_brokers（OTG 能力）与 qry_settlement_info（结算单回包），其余报文不改变状态。
func (a *AccountHandle) decodeTrading(frame []byte) (Prepared, error) {
	d := newDecoder(frame)
	b := &tdBatch{}
	var (
		aid, info string
		caps      map[string]bool
		day       string
		dayOK     bool
		hasCaps   bool
	)
	err := readObject(d, func(name string) error {
		var err error
		switch name {
		case "aid":
			aid, _, err = readString(d)
		case "data":
			err = readArray(d, func() error { return a.decodeTradeDiff(d, b) })
		case "capabilities":
			hasCaps = true
			caps = map[string]bool{}
			err = readObjectOrNull(d, func() {}, func(k string) error {
				if kind := d.PeekKind(); kind != jsontext.KindTrue && kind != jsontext.KindFalse {
					return d.SkipValue() // 只保存布尔能力
				}
				v, _, err := readBool(d)
				caps[k] = v
				return err
			})
		case "trading_day":
			day, dayOK, err = readDay(d)
		case "settlement_info":
			info, _, err = readString(d)
		default:
			err = d.SkipValue()
		}
		return err
	})
	if err == nil {
		err = finishFrame(d)
	}
	if err != nil {
		return Prepared{}, err
	}
	switch aid {
	case "rtn_data":
		return Prepared{RtnData: true, Apply: func(st Stamp) (Applied, error) { return a.apply(b, st) },
			Check: func() error { return a.checkTrades(b) }}, nil
	case "rtn_brokers":
		if !hasCaps {
			caps = map[string]bool{}
		}
		return Prepared{Apply: func(Stamp) (Applied, error) { a.caps = caps; return Applied{}, nil }}, nil
	case "qry_settlement_info":
		if !dayOK {
			return Prepared{}, nil
		}
		return Prepared{Apply: func(st Stamp) (Applied, error) { return a.settlementReply(day, info, st), nil }}, nil
	}
	return Prepared{}, nil // rsp_login 等不改变业务状态
}

// readDay 读取 trading_day：线上为整数 YYYYMMDD，也接受字符串；返回 8 位文本。
func readDay(d *jsontext.Decoder) (string, bool, error) {
	if d.PeekKind() == jsontext.KindString {
		return readString(d)
	}
	v, ok, err := readInt(d)
	if !ok || err != nil {
		return "", false, err
	}
	return strconv.FormatInt(v, 10), true, nil
}

func (a *AccountHandle) decodeTradeDiff(d *jsontext.Decoder, b *tdBatch) error {
	return readObjectOrNull(d, func() {}, func(root string) error {
		switch root {
		case "notify":
			return readObjectOrNull(d, func() {}, func(id string) error {
				if d.PeekKind() == jsontext.KindNull {
					d.ReadToken()
					return nil
				}
				p := &patch[model.Notify, model.NotifyField]{}
				if err := notifySchema.decodeObject(d, p); err != nil {
					return fmt.Errorf("notify.%s.%w", id, err)
				}
				b.ops = append(b.ops, tdOp{kind: tdNotify, key: id, p: p})
				return nil
			})
		case "trade":
			return readObjectOrNull(d, func() {}, func(user string) error {
				if user == "" || user != a.wireUser() {
					return d.SkipValue() // 其他账户的数据不复制到本账户
				}
				return readObjectOrNull(d, func() {}, func(name string) error { return decodeTradeNode(d, b, name) })
			})
		}
		return d.SkipValue()
	})
}

func decodeTradeNode(d *jsontext.Decoder, b *tdBatch, name string) error {
	switch name {
	case "accounts":
		return decodeEntries(d, b, tdAccount, accountSchema)
	case "positions":
		return decodeEntries(d, b, tdPosition, positionSchema)
	case "orders":
		return decodeEntries(d, b, tdOrder, orderSchema)
	case "trades":
		return decodeEntries(d, b, tdTrade, tradeSchema)
	case "risk_management_rule":
		return decodeEntries(d, b, tdRiskRule, riskRuleSchema)
	case "risk_management_data":
		return decodeEntries(d, b, tdRiskData, riskDataSchema)
	case "session":
		op := tdOp{kind: tdSession}
		err := readObjectOrNull(d, func() {}, func(k string) error {
			var err error
			switch k {
			case "user_id":
				op.s, _, err = readString(d)
			case "trading_day":
				op.s2, _, err = readString(d)
			default:
				err = d.SkipValue()
			}
			return err
		})
		b.ops = append(b.ops, op)
		return err
	case "trading_day":
		s, ok, err := readString(d)
		if ok {
			b.ops = append(b.ops, tdOp{kind: tdTradingDay, s: s})
		}
		return err
	case "trade_more_data":
		v, ok, err := readBool(d)
		if !ok {
			v = true // 缺省按仍未完成处理
		}
		b.ops = append(b.ops, tdOp{kind: tdMoreData, b: v})
		return err
	case "position_ready":
		v, ok, err := readBool(d)
		if ok {
			b.ops = append(b.ops, tdOp{kind: tdPositionReady, b: v})
		}
		return err
	}
	// banks / transfers / pre_insert_orders 等首版不暴露的分支：校验后跳过。
	return d.SkipValue()
}

func decodeEntries[T any, F ~uint16](d *jsontext.Decoder, b *tdBatch, kind tdKind, sc *schema[T, F]) error {
	return readObjectOrNull(d, func() {}, func(key string) error {
		if d.PeekKind() == jsontext.KindNull {
			d.ReadToken()
			b.ops = append(b.ops, tdOp{kind: kind, key: key, del: true})
			return nil
		}
		p := &patch[T, F]{}
		if err := sc.decodeObject(d, p); err != nil {
			return fmt.Errorf("%s.%w", key, err)
		}
		b.ops = append(b.ops, tdOp{kind: kind, key: key, p: p})
		return nil
	})
}
