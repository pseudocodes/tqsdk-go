// Package settlement 解析结算单查询返回的文本，对应 Python tqsdk.lib.parse_settlement_info。
//
// 结算单是中英双语的对齐表格。解析只去掉对齐用的空白，值保留原文：日期、数字、百分比与中文枚举都不转换。
// 空白与换行按 Python 3 判断（str.isspace、str.splitlines），比 Go 的 unicode.IsSpace 与 RE2 的 \s 宽。
package settlement

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ErrEmpty 表示结算单为空串或全为空白；Python 此时返回 {}。
var ErrEmpty = errors.New("settlement: empty statement")

// ParseError 是结算单格式错误。
type ParseError struct {
	Line   int    // 出错的表格行，从 1 开始，按 Python str.splitlines 计数；元数据错误时为 0
	Reason string // 与 Python SettlementInfoParseError 的消息相同
}

func (e *ParseError) Error() string { return "settlement: " + e.Reason }

// Statement 是一份结算单的解析结果。值都是去掉首尾空白后的原文。
type Statement struct {
	FuturesCompanyName string            `json:"futures_company_name"` // 制表日期所在行之前最后一个非空、非全 "-" 的行
	CreationDate       string            `json:"creation_date"`        // 制表时间 Creation Date
	ClientID           string            `json:"client_id"`            // 客户号 Client ID
	ClientName         string            `json:"client_name"`          // 客户名称 Client Name，取到行尾
	TradingDay         string            `json:"trading_day"`          // 日期 Date
	Account            AccountSummary    `json:"account"`
	Trades             []TradeRecord     `json:"trades"`    // 成交记录；没有该表时为空切片
	Positions          []PositionSummary `json:"positions"` // 持仓汇总；没有该表时为空切片
}

// AccountSummary 是资金状况。AccountID 与 Currency 必有；其余标签缺失时为空串（Python 为 None），
// 存在的值不会为空。
type AccountSummary struct {
	AccountID            string `json:"account_id"`              // 资金账号 AccountID，中英文两处一致
	Currency             string `json:"currency"`                // 币种 Currency
	BalanceBF            string `json:"balance_bf"`              // 期初结存 Balance B/F
	DepositWithdrawal    string `json:"deposit_withdrawal"`      // 出入金 Deposit/Withdrawal
	RealizedProfit       string `json:"realized_profit"`         // 平仓盈亏 Realized P/L
	MTMProfit            string `json:"mtm_profit"`              // 持仓盯市盈亏 MTM P/L
	ExerciseProfit       string `json:"exercise_profit"`         // 期权执行盈亏 Exercise P/L
	Commission           string `json:"commission"`              // 手续费 Commission
	ExerciseFee          string `json:"exercise_fee"`            // 行权手续费 Exercise Fee
	DeliveryFee          string `json:"delivery_fee"`            // 交割手续费 Delivery Fee
	NewFXPledge          string `json:"new_fx_pledge"`           // 货币质入 New FX Pledge
	FXRedemption         string `json:"fx_redemption"`           // 货币质出 FX Redemption
	ChangeInPledgeAmount string `json:"change_in_pledge_amount"` // 质押变化金额 Chg in Pledge Amt
	PremiumReceived      string `json:"premium_received"`        // 权利金收入 Premium Received
	PremiumPaid          string `json:"premium_paid"`            // 权利金支出 Premium Paid
	DeliveryProfit       string `json:"delivery_profit"`         // 交割盈亏 Delivery P/L
	InitialMargin        string `json:"initial_margin"`          // 基础保证金 Initial Margin
	BalanceCF            string `json:"balance_cf"`              // 期末结存 Balance C/F
	PledgeAmount         string `json:"pledge_amount"`           // 质押金 Pledge Amount
	ClientEquity         string `json:"client_equity"`           // 客户权益 Client Equity
	FXPledgeOccupied     string `json:"fx_pledge_occupied"`      // 货币质押保证金占用 FX Pledge Occ.
	MarginOccupied       string `json:"margin_occupied"`         // 保证金占用 Margin Occupied
	DeliveryMargin       string `json:"delivery_margin"`         // 交割保证金 Delivery Margin
	MarketValueLong      string `json:"market_value_long"`       // 多头期权市值 Market Value(long)
	MarketValueShort     string `json:"market_value_short"`      // 空头期权市值 Market Value(short)
	MarketValueEquity    string `json:"market_value_equity"`     // 市值权益 Market Value(equity)
	FundAvailable        string `json:"fund_available"`          // 可用资金 Fund Avail.
	RiskDegree           string `json:"risk_degree"`             // 风险度 Risk Degree，保留 "%"
	MarginCall           string `json:"margin_call"`             // 应追加资金 Margin Call
	ChangeInFXPledge     string `json:"change_in_fx_pledge"`     // 货币质押变化金额 Chg in FX Pledge
}

// TradeRecord 是成交记录表的一行，按列顺序对应 17 列。
type TradeRecord struct {
	Date           string `json:"date"`            // 成交日期
	InvestUnit     string `json:"invest_unit"`     // 投资单元
	Exchange       string `json:"exchange"`        // 交易所，中文简称原文
	TradingCode    string `json:"trading_code"`    // 交易编码
	Product        string `json:"product"`         // 品种
	InstrumentID   string `json:"instrument_id"`   // 合约，不带交易所前缀
	Direction      string `json:"direction"`       // 买/卖，中文原文
	HedgeType      string `json:"hedge_type"`      // 投/保，中文原文
	Price          string `json:"price"`           // 成交价
	Volume         string `json:"volume"`          // 手数
	Turnover       string `json:"turnover"`        // 成交额
	Offset         string `json:"offset"`          // 开平，中文原文
	Commission     string `json:"commission"`      // 手续费
	RealizedProfit string `json:"realized_profit"` // 平仓盈亏
	Premium        string `json:"premium"`         // 权利金收支
	TradeID        string `json:"trade_id"`        // 成交序号
	AccountID      string `json:"account_id"`      // 资金账号
}

// PositionSummary 是持仓汇总表的一行，按列顺序对应 16 列。
type PositionSummary struct {
	InvestUnit              string `json:"invest_unit"`               // 投资单元
	TradingCode             string `json:"trading_code"`              // 交易编码
	Product                 string `json:"product"`                   // 品种
	InstrumentID            string `json:"instrument_id"`             // 合约
	LongPosition            string `json:"long_position"`             // 买持
	AverageBuyPrice         string `json:"average_buy_price"`         // 买均价
	ShortPosition           string `json:"short_position"`            // 卖持
	AverageSellPrice        string `json:"average_sell_price"`        // 卖均价
	PreviousSettlementPrice string `json:"previous_settlement_price"` // 昨结算
	SettlementPrice         string `json:"settlement_price"`          // 今结算
	MTMProfit               string `json:"mtm_profit"`                // 持仓盯市盈亏
	MarginOccupied          string `json:"margin_occupied"`           // 保证金占用
	HedgeType               string `json:"hedge_type"`                // 投/保
	MarketValueLong         string `json:"market_value_long"`         // 多头期权市值
	MarketValueShort        string `json:"market_value_short"`        // 空头期权市值
	AccountID               string `json:"account_id"`                // 资金账号
}

const (
	tradeColumns    = 17
	positionColumns = 16
)

// pyWS 是 Python 3 re 中 \s（即 str.isspace）的字符集合。RE2 的 \s 只有 [\t\n\f\r ]，
// \p{Z} 补上 Unicode 空格与 U+2028/U+2029，其余几个控制字符单独列出。
const pyWS = `\t\n\v\f\r\x1c-\x1f\x{85}\p{Z}`

const (
	ws      = `[` + pyWS + `]`
	nonWS   = `[^` + pyWS + `]`
	nonWSOr = `[^` + pyWS + `|]`
)

var (
	creationDateRe = regexp.MustCompile(`(?i)Creation Date` + ws + `*[：:]` + ws + `*(` + nonWSOr + `+)`)
	clientRe       = regexp.MustCompile(`(?i)客户号` + ws + `*Client ID` + ws + `*[：:]` + ws + `*(` + nonWS + `+)` + ws + `+` +
		`客户名称` + ws + `*Client Name` + ws + `*[：:]` + ws + `*([^\r\n]*)`)
	tradingDayRe = regexp.MustCompile(`(?i)日期` + ws + `*Date` + ws + `*[：:]` + ws + `*(` + nonWSOr + `+)`)
	accountRe    = regexp.MustCompile(`(?i)资金账号` + ws + `*[：:]` + ws + `*(` + nonWS + `+).*?` +
		`AccountID` + ws + `*[：:]` + ws + `*(` + nonWS + `+)` + ws + `+Currency` + ws + `*[：:]` + ws + `*(` + nonWSOr + `+)`)
)

// accountFields 与 Python _ACCOUNT_FIELDS 同序。
var accountFields = []struct {
	re    *regexp.Regexp
	field func(*AccountSummary) *string
}{
	{accountLabel("Balance B/F"), func(a *AccountSummary) *string { return &a.BalanceBF }},
	{accountLabel("Deposit/Withdrawal"), func(a *AccountSummary) *string { return &a.DepositWithdrawal }},
	{accountLabel("Realized P/L"), func(a *AccountSummary) *string { return &a.RealizedProfit }},
	{accountLabel("MTM P/L"), func(a *AccountSummary) *string { return &a.MTMProfit }},
	{accountLabel("Exercise P/L"), func(a *AccountSummary) *string { return &a.ExerciseProfit }},
	{accountLabel("Commission"), func(a *AccountSummary) *string { return &a.Commission }},
	{accountLabel("Exercise Fee"), func(a *AccountSummary) *string { return &a.ExerciseFee }},
	{accountLabel("Delivery Fee"), func(a *AccountSummary) *string { return &a.DeliveryFee }},
	{accountLabel("New FX Pledge"), func(a *AccountSummary) *string { return &a.NewFXPledge }},
	{accountLabel("FX Redemption"), func(a *AccountSummary) *string { return &a.FXRedemption }},
	{accountLabel("Chg in Pledge Amt"), func(a *AccountSummary) *string { return &a.ChangeInPledgeAmount }},
	{accountLabel("Premium Received"), func(a *AccountSummary) *string { return &a.PremiumReceived }},
	{accountLabel("Premium Paid"), func(a *AccountSummary) *string { return &a.PremiumPaid }},
	{accountLabel("Delivery P/L"), func(a *AccountSummary) *string { return &a.DeliveryProfit }},
	{accountLabel("Initial Margin"), func(a *AccountSummary) *string { return &a.InitialMargin }},
	{accountLabel("Balance C/F"), func(a *AccountSummary) *string { return &a.BalanceCF }},
	{accountLabel("Pledge Amount"), func(a *AccountSummary) *string { return &a.PledgeAmount }},
	{accountLabel("Client Equity"), func(a *AccountSummary) *string { return &a.ClientEquity }},
	{accountLabel("FX Pledge Occ."), func(a *AccountSummary) *string { return &a.FXPledgeOccupied }},
	{accountLabel("Margin Occupied"), func(a *AccountSummary) *string { return &a.MarginOccupied }},
	{accountLabel("Delivery Margin"), func(a *AccountSummary) *string { return &a.DeliveryMargin }},
	{accountLabel("Market Value(long)"), func(a *AccountSummary) *string { return &a.MarketValueLong }},
	{accountLabel("Market Value(short)"), func(a *AccountSummary) *string { return &a.MarketValueShort }},
	{accountLabel("Market Value(equity)"), func(a *AccountSummary) *string { return &a.MarketValueEquity }},
	{accountLabel("Fund Avail."), func(a *AccountSummary) *string { return &a.FundAvailable }},
	{accountLabel("Risk Degree"), func(a *AccountSummary) *string { return &a.RiskDegree }},
	{accountLabel("Margin Call"), func(a *AccountSummary) *string { return &a.MarginCall }},
	{accountLabel("Chg in FX Pledge"), func(a *AccountSummary) *string { return &a.ChangeInFXPledge }},
}

func accountLabel(label string) *regexp.Regexp {
	return regexp.MustCompile(`(?i)` + regexp.QuoteMeta(label) + ws + `*[：:]` + ws + `*(` + nonWSOr + `+)`)
}

// Parse 解析结算单文本，行为与 Python parse_settlement_info 相同：
// 空串或全空白返回 ErrEmpty；元数据缺失、中英文资金账号不一致、表格列数不符返回 *ParseError。
// 只解析成交记录与持仓汇总两张表，平仓明细、持仓明细等其他表忽略。
func Parse(text string) (Statement, error) {
	if pyStrip(text) == "" {
		return Statement{}, ErrEmpty
	}
	lines := splitLines(text)
	creation, err := requiredMatch(creationDateRe, text, "制表日期")
	if err != nil {
		return Statement{}, err
	}
	company, err := companyName(lines, creationLine(text[:creation[0]]))
	if err != nil {
		return Statement{}, err
	}
	client, err := requiredMatch(clientRe, text, "客户信息")
	if err != nil {
		return Statement{}, err
	}
	tradingDay, err := requiredMatch(tradingDayRe, text, "交易日")
	if err != nil {
		return Statement{}, err
	}
	acct, err := requiredMatch(accountRe, text, "资金账户信息")
	if err != nil {
		return Statement{}, err
	}
	group := func(m []int, i int) string { return pyStrip(text[m[2*i]:m[2*i+1]]) }
	accountID := group(acct, 2)
	if group(acct, 1) != accountID {
		return Statement{}, &ParseError{Reason: "结算单中的资金账号不一致"}
	}
	account := AccountSummary{AccountID: accountID, Currency: group(acct, 3)}
	for _, f := range accountFields {
		if m := f.re.FindStringSubmatch(text); m != nil {
			*f.field(&account) = pyStrip(m[1])
		}
	}

	trades := []TradeRecord{}
	positions := []PositionSummary{}
	section := ""
	for i, line := range lines {
		lineNumber := i + 1
		switch {
		case strings.Contains(line, "成交记录 Transaction Record"):
			section = "trade"
			continue
		case strings.Contains(line, "持仓汇总 Positions"):
			section = "position"
			continue
		case strings.Contains(line, "平仓明细 Position Closed"), strings.Contains(line, "持仓明细 Positions Detail"):
			section = ""
			continue
		}
		if section == "" || !strings.HasPrefix(pyStrip(line), "|") {
			continue
		}
		c := splitRow(line)
		if isTableHeading(c) {
			continue
		}
		if section == "trade" {
			if err := checkColumns(c, tradeColumns, "成交记录", lineNumber); err != nil {
				return Statement{}, err
			}
			trades = append(trades, TradeRecord{
				Date: c[0], InvestUnit: c[1], Exchange: c[2], TradingCode: c[3], Product: c[4], InstrumentID: c[5],
				Direction: c[6], HedgeType: c[7], Price: c[8], Volume: c[9], Turnover: c[10], Offset: c[11],
				Commission: c[12], RealizedProfit: c[13], Premium: c[14], TradeID: c[15], AccountID: c[16],
			})
		} else {
			if err := checkColumns(c, positionColumns, "持仓汇总", lineNumber); err != nil {
				return Statement{}, err
			}
			positions = append(positions, PositionSummary{
				InvestUnit: c[0], TradingCode: c[1], Product: c[2], InstrumentID: c[3],
				LongPosition: c[4], AverageBuyPrice: c[5], ShortPosition: c[6], AverageSellPrice: c[7],
				PreviousSettlementPrice: c[8], SettlementPrice: c[9], MTMProfit: c[10], MarginOccupied: c[11],
				HedgeType: c[12], MarketValueLong: c[13], MarketValueShort: c[14], AccountID: c[15],
			})
		}
	}
	return Statement{
		FuturesCompanyName: company,
		CreationDate:       group(creation, 1),
		ClientID:           group(client, 1),
		ClientName:         group(client, 2),
		TradingDay:         group(tradingDay, 1),
		Account:            account,
		Trades:             trades,
		Positions:          positions,
	}, nil
}

// requiredMatch 返回首个匹配的子匹配下标（同 FindStringSubmatchIndex）。
func requiredMatch(re *regexp.Regexp, text, fieldName string) ([]int, error) {
	m := re.FindStringSubmatchIndex(text)
	if m == nil {
		return nil, &ParseError{Reason: "结算单缺少" + fieldName}
	}
	return m, nil
}

// creationLine 是 Python len(re.split(r"\r\n|\r|\n", prefix)) - 1，即 prefix 中这三种换行的个数。
// 它与 splitLines 的行号在出现 \v、\f、U+2028 等分隔符时不同，Python 原样保留这一差异。
func creationLine(prefix string) int {
	n := 0
	for i := 0; i < len(prefix); i++ {
		switch prefix[i] {
		case '\r':
			if i+1 < len(prefix) && prefix[i+1] == '\n' {
				i++
			}
			n++
		case '\n':
			n++
		}
	}
	return n
}

func companyName(lines []string, creationLine int) (string, error) {
	for i := min(creationLine, len(lines)) - 1; i >= 0; i-- {
		value := strings.TrimLeft(pyStrip(lines[i]), "\ufeff")
		if value != "" && strings.Trim(value, "-") != "" {
			return value, nil
		}
	}
	return "", &ParseError{Reason: "结算单缺少期货公司名称"}
}

func splitRow(line string) []string {
	columns := strings.Split(strings.Trim(pyStrip(line), "|"), "|")
	for i, c := range columns {
		columns[i] = pyStrip(c)
	}
	return columns
}

func isTableHeading(columns []string) bool {
	if len(columns) == 0 {
		return true
	}
	first := pyStrip(columns[0])
	switch first {
	case "成交日期", "投资单元":
		return true
	}
	lower, ok := pyLowerASCII(first)
	return ok && (lower == "date" || lower == "investunit") || strings.HasPrefix(first, "共")
}

func checkColumns(columns []string, want int, sectionName string, lineNumber int) error {
	if len(columns) == want {
		return nil
	}
	return &ParseError{
		Line:   lineNumber,
		Reason: fmt.Sprintf("结算单%s第%d行列数错误: 预期%d列，实际%d列", sectionName, lineNumber, want, len(columns)),
	}
}

// isPySpace 与 Python str.isspace 对单个字符的判断相同：比 unicode.IsSpace 多 \x1c-\x1f。
func isPySpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', 0x1c, 0x1d, 0x1e, 0x1f, 0x85:
		return true
	}
	return unicode.Is(unicode.Z, r)
}

// pyStrip 等同 Python 无参数的 str.strip()。
func pyStrip(s string) string { return strings.TrimFunc(s, isPySpace) }

// pyLowerASCII 返回 Python s.lower() 的结果，仅当结果全为 ASCII 时 ok。
// Python 中小写后为 ASCII 的非 ASCII 字符只有 U+212A（开尔文符号 → "k"）；
// strings.ToLower 会把 U+0130 映射为 "i"，而 Python 得到 "i̇"，因此不能直接使用。
func pyLowerASCII(s string) (string, bool) {
	var b strings.Builder
	for _, r := range s {
		switch {
		case 'A' <= r && r <= 'Z':
			b.WriteRune(r + 'a' - 'A')
		case r == 0x212a:
			b.WriteByte('k')
		case r < utf8.RuneSelf:
			b.WriteRune(r)
		default:
			return "", false
		}
	}
	return b.String(), true
}

// splitLines 等同 Python str.splitlines()：分隔符为 \r\n、\n、\r、\v、\f、\x1c、\x1d、\x1e、
// U+0085、U+2028、U+2029；末尾的分隔符不产生空行。
func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch r {
		case '\r':
			lines = append(lines, s[start:i])
			i++
			if i < len(s) && s[i] == '\n' {
				i++
			}
			start = i
			continue
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, s[start:i])
			i += size
			start = i
			continue
		}
		i += size
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
