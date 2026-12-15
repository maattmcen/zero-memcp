package server

import (
	"fmt"
	"strings"
	"time"

	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

// 时间轴上的动作：**滑**（在命中点前后看几轮）。
//
// 前提是 turnsUnder 已经把树归成轮次并按时间排好；这里只做
// 「从哪儿开始、要几轮」和「按什么筛」。

// roundWindow 从某个轮次出发，向前/向后各取若干轮。
//
// 命中点之后（更晚）算「往后」，之前算「往前」——与人在时间轴上的直觉
// 一致：翻到一条记忆，想知道「然后呢」是往后，想知道「这是怎么来的」
// 是往前。
//
// 返回的列表按时间**正序**（早 -> 晚）：读一段对话，倒着给会让人
// 在脑子里再翻一次。越界的部分静默截断——滑到时间轴尽头不是错误，
// 是到头了。
func (s *Server) roundWindow(c Caller, anchor *turn, before, after int) []*turn {
	order := s.turnsUnder(c, nil)

	// 找锚点在这一批里的位置。按地址找，不按指针——锚点可能是调用方
	// 从另一处（recall 的地址）带过来的，未必是同一批对象的成员。
	at := -1
	for i, t := range order {
		if t.rep.Project == anchor.rep.Project &&
			t.rep.Branch == anchor.rep.Branch &&
			t.dir == anchor.dir &&
			(t.dir != "" || t.rep.Path == anchor.rep.Path) {
			at = i
			break
		}
	}
	if at < 0 {
		// 锚点不在可见集合里（越权、或刚被删）。不猜，直接报——
		// 猜一个「最接近的」会让调用方以为自己在看那条记忆的上下文。
		return nil
	}
	// order 是倒序（晚 -> 早）：索引 i+1 更早，i-1 更晚。
	// 所以「往后」是减索引，「往前」是加索引——这里最容易写反，
	// 写反的表现是窗口里全是命中点之后的轮次，而调用方要的是「这是
	// 怎么来的」，拿到的是「后来怎么了」。
	first := at + before // 最早的那一头
	last := at - after   // 最晚的那一头
	if first > len(order)-1 {
		first = len(order) - 1
	}
	if last < 0 {
		last = 0
	}
	if first < last {
		return nil
	}
	out := make([]*turn, 0, first-last+1)
	for i := first; i >= last; i-- {
		out = append(out, order[i])
	}
	return out
}

// execWindow 渲染一段滑动窗口。
//
// 每轮一行（地址 + 时间 + 问句首行），与 log 同形：窗口是「看一片区域」，
// 不是「读全文」。要看某一轮的内容再 read 它的地址——两件事分开，
// 否则滑一次就把十几轮的正文全拉进上下文。
func (s *Server) execWindow(c Caller, anchor *turn, before, after int) (string, error) {
	win := s.roundWindow(c, anchor, before, after)
	if len(win) == 0 {
		return "", nil
	}
	// 已经是正序（早 -> 晚）：读一段对话，倒着给会让人在脑子里再翻一次。
	var sb strings.Builder
	for _, t := range win {
		b := t.rep
		virt := s.virtualPath(c, b.Project, b.Branch, b.Path)
		if t.dir != "" {
			virt = s.virtualPath(c, b.Project, b.Branch, t.dir)
		}
		if virt == "" {
			continue
		}
		when := "(no date)"
		if t.t != 0 {
			when = time.Unix(t.t, 0).Format("2006-01-02 15:04:05")
		}
		mark := " "
		if t.rep.Project == anchor.rep.Project && t.rep.Branch == anchor.rep.Branch &&
			t.dir == anchor.dir && (t.dir != "" || t.rep.Path == anchor.rep.Path) {
			mark = ">" // 锚点自己
		}
		sb.WriteString(fmt.Sprintf("%s %s (%s)\n", mark, virt, when))
		if snip := s.snippet(b.Addr(), "", 100); snip != "" {
			line := strings.SplitN(snip, "\n", 2)[0]
			sb.WriteString("    " + line + "\n")
		}
	}
	return strings.TrimRight(sb.String(), "\n"), nil
}

// readDirFor 取一个轮次目录下的全部文件。
//
// read --around 需要它：锚点可能来自 recall 的一个部件地址，
// 而窗口要给出整轮的地址与标签。
func (s *Server) roundFiles(repo *gitstore.Repo, branch, dir string) ([]string, error) {
	return s.dirEntries(repo, branch, dir)
}
