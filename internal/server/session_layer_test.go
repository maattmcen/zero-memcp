package server

import "testing"

// TestLayerOfAddrUnderSessions 钉住「层名不吃掉旧数据的路径前缀」。
//
// 历史数据把会话放在 `sessions/<id>/` 下面，而那些路径还在库里。判层规则
// 现在是「日期段前面那一段」（轮次里则按部件名），完全不看目录叫什么，
// 所以：旧数据认得出层，新数据（树名任意）也认得出，而且不需要知道
// 中间那一段是什么。
//
// 2026-12-09 的教训：那天的规则是「第一段目录即层名」，于是
// `sessions/<uuid>/thought/…` 判成 "sessions"，轮次外的文件全塌进同一层。
// 后果是静默的：分层 RRF 每层第 1 名都拿 1/(k+1)，塌成一层等于不分层，
// top-N 被数量最多的那一类占满，没有任何一处报错。
func TestLayerOfAddrUnderSessions(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		// 轮次部件：按文件名（父目录或祖父目录是轮次 id）。
		{"zero@main.record/sessions/01a16c84-1d47-746a-9989-62b7d862b6d3/record/2026-10-24/085/141837.765000-2-hostA/q.md", "q"},
		{"zero@main.record/sessions/01a16c84-1d47-746a-9989-62b7d862b6d3/record/2026-10-24/085/141837.765000-2-hostA/a.md", "a"},
		{"zero@dogfood.0/sessions/dogfood-sess-1/record/2026-12-09/082/134611.898743-hostB/t/000.md", "t"},
		// 轮次外的文件：日期段前面那一段。
		{"zero@main.record/sessions/01a16c84-1d47-746a-9989-62b7d862b6d3/thought/2026-11-27/101500.1-2-x.md", "thought"},
		{"zero@main.chat/sessions/01a1c87f-ac3e-75b5-8bb9-b52cc7880681/fact/2026-11-11/foo.md", "fact"},
		// 没有会话前缀的路径：同样一条规则。
		{"zero@main.chat/thought/2026-11-27/011634.888561-2784-hostB.md", "thought"},
		{"zero@main.chat/law/00-who-speaks.md", "law"},
		{"zero@main.chat/2026-11-27/a.md", ""},
	}
	for _, c := range cases {
		if got := layerOfAddr(c.addr); got != c.want {
			t.Errorf("layerOfAddr(%q) = %q, want %q", c.addr, got, c.want)
		}
	}
}
