package runtime

import (
	"bufio"
	"fmt"
	"io"
)

// readFrame 读一行 NDJSON 并返回去掉行尾的字节。
//
// NDJSON 协议：一行 = 一条完整 JSON 消息，每行必须以 \n 结束。超过 limit
// 字节视为协议错误，避免异常消息无限增长内存。
func readFrame(r *bufio.Reader, limit int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if err != nil {
			if err == bufio.ErrBufferFull {
				buf = append(buf, chunk...)
				if len(buf) > limit {
					return nil, fmt.Errorf("frame exceeds %d bytes", limit)
				}
				continue
			}
			return nil, err
		}
		buf = append(buf, chunk...)
		if len(buf) > limit {
			return nil, fmt.Errorf("frame exceeds %d bytes", limit)
		}
		return trimLineEnd(buf), nil
	}
}

// trimLineEnd 去掉行尾的 \n 与 \r。
func trimLineEnd(line []byte) []byte {
	if n := len(line); n > 0 && line[n-1] == '\n' {
		line = line[:n-1]
	}
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	return line
}

// writeFrame 写一条 NDJSON frame。
func writeFrame(w io.Writer, payload []byte) error {
	if _, err := w.Write(payload); err != nil {
		return err
	}
	if _, err := w.Write([]byte{'\n'}); err != nil {
		return err
	}
	return nil
}
