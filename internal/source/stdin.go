package source

import (
	"bufio"
	"context"
	"io"
	"os"

	"iz/internal/store"
)

type StdinSource struct {
	info SourceInfo
}

func NewStdinSource() *StdinSource {
	return &StdinSource{
		info: SourceInfo{
			ID:   "stdin",
			Path: "stdin",
			Size: 0,
		},
	}
}

func (s *StdinSource) Attach(sto *store.ChunkStore) int {
	return -1
}

func (s *StdinSource) Run(ctx context.Context, sto *store.ChunkStore) error {
	reader := bufio.NewReaderSize(os.Stdin, 256*1024)
	buf := make([]byte, 128*1024)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		n, err := reader.Read(buf)
		if n > 0 {
			sto.Append(buf[:n])
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func (s *StdinSource) Info() SourceInfo {
	return s.info
}
