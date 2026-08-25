package main

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// imageBackend is the protocol boundary between document rendering and the
// terminal-specific bytes that display one local image.
type imageBackend interface {
	Encode(path string) ([]byte, error)
}

type itermImageBackend struct{}

func (itermImageBackend) Encode(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}

	name := base64.StdEncoding.EncodeToString([]byte(filepath.Base(path)))
	var output bytes.Buffer
	fmt.Fprintf(
		&output,
		"\x1b]1337;File=name=%s;size=%d;width=auto;height=auto;preserveAspectRatio=1;inline=1:",
		name,
		info.Size(),
	)
	encoder := base64.NewEncoder(base64.StdEncoding, &output)
	if _, err := io.Copy(encoder, file); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	output.WriteByte('\a')
	return output.Bytes(), nil
}
