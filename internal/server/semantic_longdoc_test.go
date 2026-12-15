package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/open-mcp-ai/zero-memcp/internal/config"
	"github.com/open-mcp-ai/zero-memcp/internal/gitstore"
)

// 真实故障形态：一条超过模型上下文长度的文档会让后端整批返回 413，
// 于是同一批里另外十几条也一起被计成失败——它们完全无辜。
//
// 更糟的是下一轮增量重建会重试，那个长文档再次打死另一批邻居，形成
// 「一个长文档长期吃掉十几个向量」的稳态：索引里永远缺那些片，而
// status 只报一个数字，看不出是谁。
//
// 这个测试钉两件事：
//  1. 整批失败后逐条重试，邻居该嵌进去的都嵌进去
//  2. 超长的走切块取均值，整篇进向量（不是截断——截断会静默丢掉后半段）
func TestSemanticLongDocDoesNotFailItsBatch(t *testing.T) {
	const testDim = 8
	// 用真实的截断门槛当"模型上下文"，否则测不到截断路径
	const contextChars = maxEmbedChars

	var (
		// 后端实际收到过的最长输入（字符数）。
		// 用 atomic 的 CAS 更新最大值，不用互斥锁：门禁禁全部 Mutex/RWMutex
		// （internal/guard），而 httptest 的 handler 与测试主体是两个协程。
		longestIn atomic.Int64
		calls     atomic.Int64
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		calls.Add(1)

		// 任何一条超长 → 整批 413，和 Ollama 的行为一致
		for _, s := range req.Input {
			n := len([]rune(s))
			for {
				cur := longestIn.Load()
				if int64(n) <= cur || longestIn.CompareAndSwap(cur, int64(n)) {
					break
				}
			}
			if n > contextChars {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]string{
						"message": "the input length exceeds the context length",
						"type":    "api_error",
					},
				})
				return
			}
		}

		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var data []item
		for i := range req.Input {
			vec := make([]float32, testDim)
			vec[0] = 1
			data = append(data, item{Embedding: vec, Index: i})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()

	dataDir := t.TempDir()
	repo, err := gitstore.Init(filepath.Join(dataDir, "repos", "daily.git"))
	if err != nil {
		t.Fatal(err)
	}

	slices := map[string]string{
		// 邻居：正常长度
		"thought/2026-11-10/a.md": "短的一篇",
		"thought/2026-11-10/b.md": strings.Repeat("中", 50),
		// 超过上下文的那一条（"长" 是 3 字节，按字节截断会切坏 UTF-8）
		"thought/2026-11-10/c.md": strings.Repeat("长", contextChars+500), // 超过门槛 500 字
	}
	for p, body := range slices {
		if err := repo.Write("main.record", p, []byte(body), gitstore.ModeContent); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repo.Commit("main.record", "seed"); err != nil {
		t.Fatal(err)
	}

	s1, err := New(Config{DataDir: dataDir, DefaultBranch: "main.record", Listen: "127.0.0.1:0", IndexEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	waitIndexReady(t, s1)
	s1.cfg.Semantic.VectorDir = filepath.Join(dataDir, "vectors")
	s1.cfg.Semantic.BatchSize = 10 // 三条同批，长文档就在这一批里
	s1.cfg.Semantic.Providers = []config.SemanticProvider{
		{Label: "mock", Kind: "http", Endpoint: srv.URL, Model: "mock", Dim: testDim},
	}
	s1.initSemantic()
	waitForSemanticReady(t, s1)

	got := s1.semantic.getActive().idx.Len()
	s1.Close()

	// 三条都得进索引：长文档切块后成功，邻居不受牵连。
	if got != 3 {
		t.Fatalf("应有 3 条向量（长文档切块后也应成功），实际 %d", got)
	}

	// 后端应当既收到过超限的原文（整批那一次），也收到过切块后的合法长度。
	// 只断言「最终不超过上限」是测不出来的：上限内本来就会成功。
	if longestIn.Load() <= int64(contextChars) {
		t.Fatalf("后端从未收到超过 %d 字符的输入，说明这片根本没超限，测试没测到超限路径", contextChars)
	}
	if calls.Load() < 3 {
		t.Fatalf("应发生整批失败后的逐条重试，实际只有 %d 次请求", calls.Load())
	}
}

// 短文档（字符数没超 maxEmbedChars）也可能 413：后端按 token 判长度，
// 而字符与 token 没有固定换算——同一片正文 3,200 字能过、3,400 字 413
// （代码多），纯中文 6,000 字也能过。
//
// 这条测试钉的是修复后的行为：413 之后**不许截断**，必须切块把整篇嵌完。
// 截断的后果是「后半段永远搜不到，且没有任何报错」——它不会让任何
// 测试失败，只会让检索静默地少一半内容。
func TestShortSliceOverTokenLimitIsChunkedNotTruncated(t *testing.T) {
	const testDim = 8
	const tokenLimitChars = 3000 // 模拟后端的真实上下文（按 token，这里用字符近似）

	// 后端收到的所有输入，按到达顺序拼接后必须等于原文：
	// 少一个字就说明有内容被丢了。
	var sent atomic.Pointer[[]string]
	empty := []string{}
	sent.Store(&empty)
	record := func(s string) {
		for {
			cur := sent.Load()
			next := append(append([]string{}, *cur...), s)
			if sent.CompareAndSwap(cur, &next) {
				return
			}
		}
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		for _, s := range req.Input {
			if len([]rune(s)) > tokenLimitChars {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error": map[string]string{"message": "the input length exceeds the context length"},
				})
				return
			}
			record(s) // 只记成功收下的：413 的那几次没有进向量
		}
		type item struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}
		var data []item
		for i := range req.Input {
			vec := make([]float32, testDim)
			vec[0] = 1
			data = append(data, item{Embedding: vec, Index: i})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()

	// 长度：没超 maxEmbedChars（所以走直嵌），但超了后端真实的 token 上限。
	// 每 5 个字一个单元、单元内容各不相同：切块后拼起来才能验证
	// 「每一段都送进去了」，而不会因为块内容相同而误判。
	const unit = 5
	var sb strings.Builder
	for i := 0; i < (tokenLimitChars+1000)/unit; i++ {
		sb.WriteString(fmt.Sprintf("%04d记", i))
	}
	body := sb.String()
	if n := len([]rune(body)); n > maxEmbedChars {
		t.Fatalf("测试前提不成立：正文 %d 字超过了 maxEmbedChars=%d，会直接走切块而测不到直嵌失败", n, maxEmbedChars)
	}

	dataDir := t.TempDir()
	repo, err := gitstore.Init(filepath.Join(dataDir, "repos", "daily.git"))
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Write("main.record", "thought/2026-11-10/c.md", []byte(body), gitstore.ModeContent); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Commit("main.record", "seed"); err != nil {
		t.Fatal(err)
	}

	s1, err := New(Config{DataDir: dataDir, DefaultBranch: "main.record", Listen: "127.0.0.1:0", IndexEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	waitIndexReady(t, s1)
	s1.cfg.Semantic.VectorDir = filepath.Join(dataDir, "vectors")
	s1.cfg.Semantic.BatchSize = 10
	s1.cfg.Semantic.Providers = []config.SemanticProvider{
		{Label: "mock", Kind: "http", Endpoint: srv.URL, Model: "mock", Dim: testDim},
	}
	s1.initSemantic()
	waitForSemanticReady(t, s1)

	got := s1.semantic.getActive().idx.Len()
	s1.Close()

	if got != 1 {
		t.Fatalf("这片应当嵌进去，实际索引里只有 %d 条向量", got)
	}

	var gotText strings.Builder
	seen := map[string]bool{}
	for _, s := range *sent.Load() {
		if seen[s] || !strings.Contains(body, s) {
			// 重试过的同一块只算一次；不属于本文的（如可用性探测 "ping"）不算
			continue
		}
		seen[s] = true
		gotText.WriteString(s)
	}
	if gotText.String() != body {
		t.Fatalf("切块后送进后端的文本与原文不一致：收到 %d 字，原文 %d 字（说明有内容被截掉）",
			len([]rune(gotText.String())), len([]rune(body)))
	}
}
