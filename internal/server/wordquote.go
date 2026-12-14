package server

import "strings"

// 值的切词：调用方手写的引号在内部这一层要认，但拍平层不许自己加引号。
//
// # 为什么这里只拆不加
//
// 语法层（termcp）已经把一句话解析成了 Statement：Op / Args / Flags。
// 但内部还有一层：Statement 被 reconstructCmd 拍平成一行字符串，各动词
// 再用 splitWords 读回来。**拍平是有损的**——`grep "-i"` 里的 -i 是数据
// （搜索词），拍平后变成 `grep -i`，读回来就是开关。
//
// 曾经想在这里补一半：让拍平层给「像开关的值」自动加引号（needsQuote /
// quoteWord / joinWords）。那是错的——引号是**调用方**的表达，不是拍平层
// 的发明。termcp 早就把引号剥掉了，Args 里剩下的是光秃秃的值；拍平层再加
// 一对，等于凭空宣布「这是数据」，于是 `grep -z foo` 里的 -z 也被护住、
// 未知开关不再报错。实测（2026-12-07）：`grep -- "--at"` 解析正确
// （args=["--at"]），拍平后成 `grep "--at"`，splitScopes 切出带引号的
// pattern，搜不到；而 `grep "-i"` 更糟——直接变成开关，搜索词消失，
// 返回全库命中。
//
// 数据的保护在入口做：dashDashToArgs 把 `--` 后的词编码成原子，那才是
// 调用方真正表达过「这是数据」的地方（见 reconstructCmd 的注释）。
// 这一层只负责**读**：调用方（人、脚本、测试）手写的引号要认，因为那是
// 他唯一能表达「这是数据」的手段。

func splitWords(s string) []string {
	ws := words(s)
	out := make([]string, 0, len(ws))
	for _, w := range ws {
		out = append(out, w.Text)
	}
	return out
}

// word 是一个切出来的词，以及它是否被引号保护过。
//
// 为什么要带这个标志：`grep "-i"` 与 `grep -i` 在字节层面只差两个引号，
// 语义却相反——前者是「搜 -i 这个串」，后者是「不区分大小写」。
// 切词时把引号扔掉就等于把这个区别扔掉，而它是调用方唯一能表达
// 「这是数据」的手段。
type word struct {
	Text string
	// Quoted 表示这个词在原串里被引号包着，因此**永远是数据**。
	Quoted bool
}

// words 按空白切词，并记住每个词是否被引号保护。
func words(s string) []word {
	var out []word
	var cur strings.Builder
	inQuote := byte(0)
	started := false
	quoted := false
	flush := func() {
		if started || cur.Len() > 0 {
			out = append(out, word{Text: cur.String(), Quoted: quoted})
		}
		cur.Reset()
		started = false
		quoted = false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case inQuote != 0:
			if c == inQuote {
				inQuote = 0
				continue
			}
			cur.WriteByte(c)
		case c == '\'' || c == '"':
			inQuote = c
			started = true
			quoted = true
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			flush()
		default:
			cur.WriteByte(c)
			started = true
		}
	}
	flush()
	return out
}

// dataWords 只返回被引号保护过的词——它们是纯数据，不参与任何开关判定。
func quotedWordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range words(s) {
		if w.Quoted {
			out[w.Text] = true
		}
	}
	return out
}
