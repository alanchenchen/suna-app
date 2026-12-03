package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
)

// maxServeOutputBytes 限制 `suna serve --json` 单行输出，防止异常输出撑爆内存。
const maxServeOutputBytes = 64 << 10

// readServeOutput 读取 `suna serve --json` 的第一行 JSON。
//
// 不能用 exec.Cmd.Output：serve 启动的 detached daemon 会继承父进程 stdout，
// Output 会一直等到 daemon 退出，把健康的 ready 响应变成超时。这里读到第一行
// 就返回，随后由调用方决定是否结束进程。
func readServeOutput(ctx context.Context, command *exec.Cmd) ([]byte, error) {
	stdout, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		return nil, err
	}
	// ctx 取消时主动关闭管道并杀进程，避免读阻塞掩盖取消。
	stop := context.AfterFunc(ctx, func() {
		_ = stdout.Close()
		_ = command.Process.Kill()
	})
	line, readErr := readLine(bufio.NewReader(stdout), maxServeOutputBytes)
	stopped := stop()
	waitErr := command.Wait()

	if readErr != nil {
		if ctx.Err() != nil || !stopped {
			return nil, ctx.Err()
		}
		return nil, readErr
	}
	if waitErr != nil {
		return nil, waitErr
	}
	return line, nil
}

// readLine 读一行 NDJSON，超过 limit 字节即失败。
func readLine(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if err != nil {
			if err == bufio.ErrBufferFull {
				buf = append(buf, chunk...)
				if len(buf) > limit {
					return nil, fmt.Errorf("output exceeds %d bytes", limit)
				}
				continue
			}
			if err == io.EOF && len(buf) > 0 {
				return buf, nil
			}
			return nil, err
		}
		buf = append(buf, chunk...)
		if len(buf) > limit {
			return nil, fmt.Errorf("output exceeds %d bytes", limit)
		}
		return []byte(strings.TrimSpace(string(buf))), nil
	}
}

func decodeJSON(data []byte, v any) error {
	return json.Unmarshal(data, v)
}

// isLoopbackEndpoint 校验 endpoint 是 loopback 地址。
//
// Runtime 的 TCP transport 只监听 loopback 且无 TLS/认证，App 必须拒绝其它地址，
// 否则会把本机 Agent 暴露给外部网络。
func isLoopbackEndpoint(endpoint string) bool {
	host, _, err := net.SplitHostPort(endpoint)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
