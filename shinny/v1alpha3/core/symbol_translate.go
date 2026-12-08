package core

import (
	"bytes"
	"regexp"
)

// 组合合约代码转换，对应 Python tqsdk/translator.py（3.10.2 起）。
//
// 行情服务把上期所/能源中心组合写作 "SHFE.ad2701-ad2702"、组合品种写作 "ad-ad"；交易服务与用户代码使用
// CTP 形态 "SHFE.SP ad2701&ad2702"、"SP ad&ad"。与 Python 相同，转换作用于整段 JSON 文本：
//   - 网络路由（行情与交易）收到的每帧做 mdToCTP；
//   - 行情路由发出的每帧做 ctpToMD（行情只发 subscribe_quote / set_chart / ins_query / peek_message，
//     与 Python 只转换前三种等价）；交易出站与本地路由不转换。
//
// 规则按 Python re.sub 语义执行：自左向右、互不重叠；规则一把前后各一个分隔字符算进匹配，
// 两个只隔一个字符、且不带交易所前缀的组合代码，后一个不会被转换（与 Python 一致）。

var (
	// Python _MD_DATED_COMBO_PATTERN。[^...] 在 Go 中按 rune 匹配，与 Python 按字符匹配一致。
	mdDatedCombo = regexp.MustCompile(`([^a-zA-Z0-9_-])([a-z]{2})([0-9]{4})-([a-z]{2})([0-9]{4})([^a-zA-Z0-9_-])`)
	// Python _MD_PLAIN_COMBO_PATTERN。
	mdPlainCombo = regexp.MustCompile(`"([a-z]{2})-([a-z]{2})"`)
	// Python _CTP_COMBO_PATTERN。
	ctpCombo = regexp.MustCompile(`(SHFE|INE)\.SPC? ([a-z]{2}[0-9]{4})&([a-z]{2}[0-9]{4})`)
	// Python _CTP_PLAIN_COMBO_PATTERN。
	ctpPlainCombo = regexp.MustCompile(`\ASPC? ([a-z]{2})&([a-z]{2})\z`)
)

// routeXlate 是一条网络路由的文本转换；字段为 nil 表示该方向不转换。
type routeXlate struct {
	in  func([]byte) []byte // reader 收到的每帧，在解码之前
	out func([]byte) []byte // writer 写出的每帧
}

var (
	marketXlate  = routeXlate{in: mdToCTP, out: ctpToMD}
	tradingXlate = routeXlate{in: mdToCTP}
)

func isLower(c byte) bool { return 'a' <= c && c <= 'z' }
func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// mayHaveMDCombo 是两条规则的快速预检：两条规则都要求 "-" 之后紧跟两个小写字母，
// 之前是数字（规则一）或小写字母（规则二）。行情帧绝大多数不满足，避免运行正则。
func mayHaveMDCombo(frame []byte) bool {
	for i := 1; i+2 < len(frame); i++ {
		i0 := bytes.IndexByte(frame[i:len(frame)-2], '-')
		if i0 < 0 {
			return false
		}
		i += i0
		if p := frame[i-1]; (isDigit(p) || isLower(p)) && isLower(frame[i+1]) && isLower(frame[i+2]) {
			return true
		}
	}
	return false
}

// mdToCTP 把行情形态的组合代码转换为 CTP 形态（Python MD_TO_CTP，两条规则依次执行）。
// 无匹配时原样返回同一切片。
func mdToCTP(frame []byte) []byte {
	if !mayHaveMDCombo(frame) {
		return frame
	}
	out := mdDatedCombo.ReplaceAllFunc(frame, func(m []byte) []byte {
		g := mdDatedCombo.FindSubmatch(m)
		return comboText(g[1], g[2], g[3], g[4], g[5], g[6])
	})
	return mdPlainCombo.ReplaceAllFunc(out, func(m []byte) []byte {
		g := mdPlainCombo.FindSubmatch(m)
		return comboText([]byte(`"`), g[1], nil, g[2], nil, []byte(`"`))
	})
}

// comboText 拼出 prefix + "SP"/"SPC" + " " + left + "&" + right + suffix；两腿品种相同为 SP。
func comboText(prefix, lp, lm, rp, rm, suffix []byte) []byte {
	kind := "SPC"
	if bytes.Equal(lp, rp) {
		kind = "SP"
	}
	b := make([]byte, 0, len(prefix)+len(kind)+len(lp)+len(lm)+len(rp)+len(rm)+len(suffix)+2)
	b = append(b, prefix...)
	b = append(b, kind...)
	b = append(b, ' ')
	b = append(b, lp...)
	b = append(b, lm...)
	b = append(b, '&')
	b = append(b, rp...)
	b = append(b, rm...)
	return append(b, suffix...)
}

// ctpToMD 把上期所/能源中心的 CTP 组合代码转换为行情形态（Python CTP_TO_MD）。无匹配时原样返回。
func ctpToMD(frame []byte) []byte {
	if bytes.IndexByte(frame, '&') < 0 {
		return frame
	}
	return ctpCombo.ReplaceAll(frame, []byte("${1}.${2}-${3}"))
}

// ctpPlainComboToMD 把 CTP 组合品种 "SP au&au" / "SPC au&ag" 转换为行情形态 "au-au" / "au-ag"
// （Python CTP_PLAIN_COMBO_TO_MD）；不匹配时返回 false。
func ctpPlainComboToMD(product string) (string, bool) {
	if !ctpPlainCombo.MatchString(product) {
		return "", false
	}
	return ctpPlainCombo.ReplaceAllString(product, "${1}-${2}"), true
}
