package server

import (
	"strings"

	"github.com/open-mcp-ai/zero-memcp/internal/config"
	"github.com/open-mcp-ai/zero-memcp/internal/memory"
)

// 召回分层（recall lanes）。
//
// 这个文件回答一个问题：**一条命中该归到哪一张榜单上**。
//
// 背景：索引是全部分支的合集。知识层（main 上的 04-names.md / SKILL.md /
// law/）只有几十篇，同一棵树里的会话记录有十几万篇。合成一条榜单排名次时，
// 知识层永远排在几千名之后，被 limit 截断——症状不是报错，是
// 「搜自己叫什么，返回的全是聊天记录」。实测 2026-12-10，140762 篇，
// 前 8 条全是 sessions/ 与 thought/，main 上的 04-names.md 一条都没有。
//
// 正确的道理是「名次只在同层内可比」。早先的修法是在融合代码里写死一个
// `br == "main"` 的特例——道理对，形状错：人设分支改名就静默失效，
// 文件夹级分层无从表达，而且和 srecall 里已有的通用分层机制没接上。
//
// 现在分层是配置（[[index.scope]]），融合只有一份实现（internal/rrf）。

// recallLane 是一条已编译好的召回范围。
type recallLane struct {
	name   string
	weight float64
	match  func(addr string) bool
}

// compileLanes 把配置里的 scope 声明编译成判定函数。
//
// 判定必须是**纯函数**：从地址自身读出项目、分支、路径，不查任何服务端
// 记住的状态。早先的分层判据用过业务词表白名单（thought/record/fact），
// 2026-12-06 布局一改，10 万篇静默归进同一个空层，分层当场退化成
// 「什么都不分」，而且不报错。
func compileLanes(scopes []config.IndexScope) []recallLane {
	out := make([]recallLane, 0, len(scopes))
	for _, sc := range scopes {
		sc := sc
		out = append(out, recallLane{
			name:   sc.Name,
			weight: sc.Weight,
			match: func(addr string) bool {
				proj, br, p, ok := memory.SplitID(addr)
				if !ok {
					// 没有 project@branch 前缀的扁平地址：只按路径判。
					return sc.MatchScope("", "", addr)
				}
				return sc.MatchScope(proj, br, p)
			},
		})
	}
	return out
}

// laneQuota 给每条 lane 各自的候选名额。
//
// 为什么要有配额：一次 SearchCovered 按分数降序走候选，每条候选落到
// 第一条匹配的 lane。若不限名额，文档最多的那条 lane（通常是全量的
// catch-all）会吃掉整个候选池，其余 lane 一条都拿不到——这正是要
// 解决的问题本身。
//
// 每条 lane 给自己的 perLane 个名额，**不是**把池子均分：
// 均分会让 catch-all 之外的 lane 把名额浪费在空匹配上，而真正有内容的
// catch-all 却只拿到 1/len(lanes)。名额是「这条 lane 最多取几条」，
// 总池子由调用方按 perLane × len(lanes) 向索引申请。
func laneQuota(lanes []recallLane, perLane int) map[int]int {
	q := make(map[int]int, len(lanes))
	if perLane < 1 {
		perLane = 1
	}
	for i := range lanes {
		q[i] = perLane
	}
	return q
}

// assignLanes 把一批已按分数降序的命中切成每条 lane 自己的榜单。
//
// 一条命中只进**第一条**匹配的 lane：声明顺序即优先级，窄的写前面，
// 宽的写后面。这让人可以写
//
//	[[index.scope]] name="law"  branch="main" dir="skills/law/"
//	[[index.scope]] name="all"
//
// 表达「law/ 单独一榜，其余的都归 all」。
//
// 为什么不做成一条命中进多榜：那样它在融合里会拿多次分，等于给这条路
// 偷偷加权，而权重应该明写（IndexScope.Weight）。
//
// 顺序写错的后果是静默的：把 `all` 写前面，它会把候选池吃光，
// 后面所有窄 lane 一条都拿不到——看起来像「分层配了没生效」。
func assignLanes(lanes []recallLane, addrs []string, quota map[int]int) [][]string {
	out := make([][]string, len(lanes))
	if len(lanes) == 0 {
		return out
	}
	for _, addr := range addrs {
		for i := range lanes {
			if quota[i] <= 0 {
				continue
			}
			if !lanes[i].match(addr) {
				continue
			}
			out[i] = append(out[i], addr)
			quota[i]--
			break
		}
	}
	return out
}

// laneLabel 给 status / 诊断回显：这次查询实际用了哪几条 lane。
func laneLabel(lanes []recallLane) string {
	if len(lanes) == 0 {
		return ""
	}
	names := make([]string, len(lanes))
	for i, l := range lanes {
		names[i] = l.name
	}
	return strings.Join(names, ",")
}
