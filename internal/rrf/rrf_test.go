package rrf

import "testing"

// 全项目唯一的融合实现，钉住三条：名次而非分数、双路叠加、分层各自从 1 起。

func TestAddRanksNotScores(t *testing.T) {
	f := New[string]()
	// 第一路的分数刻意不给——RRF 只吃名次，调用方不该传分数进来。
	f.Add("lexical", []string{"a", "b"})
	f.Add("semantic", []string{"b", "c"})

	got := f.Result(nil)
	if len(got) != 3 {
		t.Fatalf("应当有 3 条，实际 %d", len(got))
	}
	// b 两路都排第 2，1/62 + 1/61，必然第一。
	if got[0].Key != "b" {
		t.Fatalf("双路命中的 b 应当排第一，实际 %q", got[0].Key)
	}
	// a 只有一路第 1（1/61），c 只有一路第 2（1/62），a 必须在前。
	if got[1].Key != "a" || got[2].Key != "c" {
		t.Fatalf("单路命中应当按名次排：a 第 1、c 第 2，实际 %q, %q", got[1].Key, got[2].Key)
	}
}

func TestRoutesTracksMultiplicity(t *testing.T) {
	f := New[string]()
	f.Add("lexical", []string{"a"})
	f.Add("semantic", []string{"a"})
	if rs := f.Routes("a"); len(rs) != 2 {
		t.Fatalf("a 应当有两路来源，实际 %v", rs)
	}
	if rs := f.Routes("nosuch"); len(rs) != 0 {
		t.Fatalf("未登记的条目应当返回空，实际 %v", rs)
	}
}

// 分层：每层的第 1 名都拿 1/61——这正是「知识层不被会话记录淹没」的机制。
func TestAddLayeredResetsRankPerLayer(t *testing.T) {
	layer := func(s string) string {
		if len(s) > 0 && s[0] == 'k' {
			return "knowledge"
		}
		return "session"
	}
	f := New[string]()
	// session 层有 20 条，knowledge 只有 1 条且排在最末。
	items := []string{"s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9", "s10",
		"s11", "s12", "s13", "s14", "s15", "s16", "s17", "s18", "s19", "k1"}
	f.AddLayered("lexical", items, layer)

	// knowledge 层唯一的条目拿 1/61，与 session 层第 1 名同分。
	if got, want := f.Score("k1"), 1.0/(K+1); got != want {
		t.Fatalf("分层后 k1 应当拿 %v（层内第 1 名），实际 %v", want, got)
	}
	if got, want := f.Score("s1"), 1.0/(K+1); got != want {
		t.Fatalf("s1 应当拿 %v，实际 %v", want, got)
	}
	// 不分层时 k1 会拿 1/81，被淹没。
	flat := New[string]()
	flat.Add("lexical", items)
	if got, want := flat.Score("k1"), 1.0/(K+20); got != want {
		t.Fatalf("不分层时 k1 应当拿 %v，实际 %v", want, got)
	}
	if flat.Score("k1") >= flat.Score("s1") {
		t.Fatal("不分层时 k1 不应与 s1 同分——这条测试的立论前提是错的")
	}
}

func TestWeightZeroSilencesLane(t *testing.T) {
	f := New[string]()
	f.AddWeighted("muted", []string{"a", "b"}, 0)
	f.AddWeighted("live", []string{"c"}, 1)
	if f.Score("a") != 0 || f.Score("b") != 0 {
		t.Fatal("weight 0 应当完全不贡献分数")
	}
	if f.Score("c") == 0 {
		t.Fatal("weight 1 应当正常贡献")
	}
}

func TestResultIsDeterministic(t *testing.T) {
	// 同分时若依赖 map 遍历顺序，同一个查询两次会给出不同次序。
	var first []string
	for run := 0; run < 5; run++ {
		f := New[string]()
		f.Add("a", []string{"x", "y", "z"})
		var keys []string
		for _, r := range f.Result(func(a, b string) bool { return a < b }) {
			keys = append(keys, r.Key)
		}
		if run == 0 {
			first = keys
			continue
		}
		for i := range keys {
			if keys[i] != first[i] {
				t.Fatalf("第 %d 次结果与第一次不同：%v vs %v", run, keys, first)
			}
		}
	}
}
