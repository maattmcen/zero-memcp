package server

import "testing"

// transientEmbedError 的分界决定了「后端断了」与「这片内容嵌不进去」
// 两种故障的处置：前者下一轮重试（几十秒），后者进 2 小时退避。
//
// 分错方向的代价不对称：
//   - 把环境故障判成内容故障：服务早就恢复了，索引却要等两小时才补，
//     而 status 只报数字（这就是注释里记的那次 3060 断网事故）。
//   - 把内容故障判成环境故障：每轮都重试、每轮都二分隔离一整批，
//     但不会丢东西。
//
// 所以这里钉住的是**实际出现过的报错文案**，尤其是 Windows 的措辞
// （"actively refused it" 里没有 "connection refused"）。
func TestTransientEmbedErrorClassifiesRealMessages(t *testing.T) {
	// 环境不可用：都应当判成 transient（下一轮重试，不退避）
	env := []string{
		// Windows：本地 ollama 没起来（Go 的 connectex 文案）
		`all embedding providers are unavailable: Post "http://127.0.0.1:11434/v1/embeddings": dial tcp 127.0.0.1:11434: connectex: No connection could be made because the target machine actively refused it.`,
		// Linux/macOS 的同一件事
		`all embedding providers are unavailable: Post "http://10.126.160.199:11434/v1/embeddings": dial tcp 10.126.160.199:11434: connect: connection refused`,
		// 对端消失
		`all embedding providers are unavailable: Post "http://10.126.160.199:11434/v1/embeddings": read tcp: wsarecv: An existing connection was forcibly closed by the remote host.`,
		// 超时
		`all embedding providers are unavailable: context deadline exceeded`,
		// DNS
		`all embedding providers are unavailable: dial tcp: lookup ck-main: no such host`,
		// 整条链的备注文案
		`all providers failed: connection refused`,
	}
	for _, m := range env {
		if !transientEmbedError(m) {
			t.Errorf("应当判为环境不可用（下一轮重试）：%s", m)
		}
	}

	// 内容问题：不能判成 transient，否则永远重试、永远二分隔离。
	// 413 的真实文案来自日志（Ollama 返回的 JSON）。
	content := []string{
		`all embedding providers are unavailable: http://127.0.0.1:11434/v1/embeddings returned 413: {"error":{"message":"the input length exceeds the context length","type":"api_error","param":null,"code":null}}`,
		`embedding backend unavailable: http://127.0.0.1:11434/v1/embeddings returned 400: {"error":{"message":"invalid input"}}`,
		`backend returned an empty vector`,
	}
	for _, m := range content {
		if transientEmbedError(m) {
			t.Errorf("应当判为内容问题（进退避）：%s", m)
		}
	}
}
