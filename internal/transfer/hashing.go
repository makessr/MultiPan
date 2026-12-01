package transfer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
)

// hashContent reads exactly size bytes and returns their lowercase SHA-256.
// A different amount of data is rejected instead of being silently hashed.
func hashContent(ctx context.Context, r io.Reader, size int64, progress func(int64)) (string, error) {
	h := sha256.New()
	buf := make([]byte, 128<<10)
	var n int64
	reader := io.LimitReader(r, size+1)
	for {
		if e := ctx.Err(); e != nil {
			return "", e
		}
		count, e := reader.Read(buf)
		if count > 0 {
			n += int64(count)
			h.Write(buf[:count])
			if progress != nil {
				progress(n)
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return "", e
		}
	}
	if n != size {
		return "", errors.New("内容大小与原文件不符")
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
