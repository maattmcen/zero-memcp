// Package rrf 实现 Reciprocal Rank Fusion——本项目里唯一的融合实现。
//
// 为什么要有这个包：融合这件事原来在五个地方各写了一遍（recall 的 HTTP
// 热路径、MCP 的 recall 动词、srecall、多模型语义索引、词关联图），
// 常数 60 被定义了 5 次，其中 2 次是字面量。同一个概念抄五遍的后果不是
// 「行数多」，而是它们会各自漂移：一处加了分层、一处没有，一处按分数
// 加权、一处按名次，而调用方看不出来两者的结果为什么不同。
//
// # 为什么按名次而不按分数
//
// 要融合的两路分数尺度不可比：BM25 随语料规模漂，余弦相似度恒在 0..1，
// 共现权重能到几百。直接比数值，量纲大的那一路永远赢——不是因为更相关，
// 只因为它的数更大。RRF 只用名次，不需要知道任何一路的分布，也不怕离群值。
//
// # 分层（layered）
//
// 光分路还不够：每一路里，不同种类的内容仍然同台竞争名次。思维链逐字
// 复述查询词的概率极高、篇幅又长，在 BM25 里天然吃掉靠前的名次，一次
// 讨论就能把 top-N 铺满，跨日期的事实记录根本进不了名单。
//
// 改法不是给思维链乘一个魔法系数，而是把「层」当第三个维度拆成独立榜单：
// 每层的第 1 名都拿 1/(k+1)，名次只在**同层内**比较。这样一条记录不再
// 需要越过一堆思维链才能露头，它只需要是记录里最相关的那个。
//
// 力度由名次自己决定，不靠人拍的系数。
package rrf

import "sort"

// K 是 RRF 的平滑常数。
//
// 60 是信息检索里的常用默认值：它让前几名的差距不至于过分悬殊，
// 又保证「两路都排第一」明显强于「只有一路排第一」。
// 全项目只有这一个定义，改这里就是改全部。
const K = 60.0

// Result 是一条融合结果。
type Result[T comparable] struct {
	Key   T
	Score float64
}

// Fuser 累积多路的融合分。
//
// 零值不可用，用 New 构造。它不是并发安全的：调用方各自持有自己的
// Fuser，融合本身是一次请求内的纯计算。
type Fuser[T comparable] struct {
	score  map[T]float64
	routes map[T][]string
	order  []T // 首次出现顺序，用作没有 tieBreak 时的稳定次序
	seen   map[T]bool
}

// New 构造一个空 Fuser。
func New[T comparable]() *Fuser[T] {
	return &Fuser[T]{
		score:  map[T]float64{},
		routes: map[T][]string{},
		seen:   map[T]bool{},
	}
}

// Add 按名次登记一路候选：items 必须已按该路自己的分数降序。
//
// route 只用于诊断（「这条命中的是哪一路」），不参与打分。
func (f *Fuser[T]) Add(route string, items []T) {
	f.AddWeighted(route, items, 1)
}

// AddWeighted 与 Add 相同，但整路的贡献乘上 weight。
//
// weight 是给「配置里声明了这一路的相对重要性」用的，不是给某一层
// 编的魔法系数——层靠 AddLayered 拆榜，不靠权重压。
func (f *Fuser[T]) AddWeighted(route string, items []T, weight float64) {
	if weight == 0 {
		return
	}
	for i, key := range items {
		f.add(key, route, weight/(K+float64(i+1)))
	}
}

// AddLayered 按名次登记一路候选，但名次在**每层内**独立从 1 开始。
//
// layer 必须能从条目自身直接读出（路径结构、类型标记），不能依赖服务端
// 记住的业务词表——那种判据会在布局变更后静默失效：所有条目塌进同一个
// 空层，分层当场退化成「什么都不分」，而且不报错。
func (f *Fuser[T]) AddLayered(route string, items []T, layer func(T) string) {
	f.AddLayeredWeighted(route, items, layer, 1)
}

// AddLayeredWeighted 是 AddLayered 加上整路权重。
func (f *Fuser[T]) AddLayeredWeighted(route string, items []T, layer func(T) string, weight float64) {
	if weight == 0 {
		return
	}
	perLayer := map[string]int{}
	for _, key := range items {
		l := ""
		if layer != nil {
			l = layer(key)
		}
		perLayer[l]++
		f.add(key, route, weight/(K+float64(perLayer[l])))
	}
}

func (f *Fuser[T]) add(key T, route string, delta float64) {
	f.score[key] += delta
	if !f.seen[key] {
		f.seen[key] = true
		f.order = append(f.order, key)
	}
	if route == "" {
		return
	}
	for _, r := range f.routes[key] {
		if r == route {
			return
		}
	}
	f.routes[key] = append(f.routes[key], route)
}

// Score 返回某个条目的融合分。没登记过返回 0。
func (f *Fuser[T]) Score(key T) float64 { return f.score[key] }

// Routes 返回贡献过这个条目的路由名，按登记顺序。
//
// 只有一个元素说明它只被一路找到；两个以上说明多路都命中——
// 这正是 RRF 想要的叠加，也是调用方判断「这条可信度更高」的依据。
func (f *Fuser[T]) Routes(key T) []string {
	src := f.routes[key]
	out := make([]string, len(src))
	copy(out, src)
	return out
}

// Len 返回已登记的条目数。
func (f *Fuser[T]) Len() int { return len(f.order) }

// Result 按融合分降序返回全部条目。
//
// tieBreak 为 nil 时，同分条目保持首次出现顺序——由于输入本身就是
// 确定顺序，结果仍然可重复（map 遍历顺序随机，所以不能靠它排）。
func (f *Fuser[T]) Result(tieBreak func(a, b T) bool) []Result[T] {
	out := make([]Result[T], 0, len(f.order))
	for _, key := range f.order {
		out = append(out, Result[T]{Key: key, Score: f.score[key]})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if tieBreak != nil {
			return tieBreak(out[i].Key, out[j].Key)
		}
		return false
	})
	return out
}
