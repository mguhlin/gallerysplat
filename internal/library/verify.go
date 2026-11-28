package library

import (
	"context"
	"errors"
	"fmt"
)

func (l *Library) Verify(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if e := lockWriter(l.writer); e != nil {
		return errors.New("another GallerySplat operation is writing this library")
	}
	defer unlockWriter(l.writer)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	_ = l.Root.Remove("cancel-import")
	p := Progress{Running: true, Message: "Verifying managed files"}
	publish, finish := l.progressPublisher(p, cancel, nil)
	defer func() { p.Running = false; publish(p); finish() }()
	offset := 0
	for {
		page, e := l.List(Filter{Offset: offset, Limit: 240})
		if e != nil {
			p.Message = e.Error()
			return e
		}
		if len(page.Items) == 0 {
			p.Message = "All managed files passed SHA-256 verification"
			return nil
		}
		for _, i := range page.Items {
			if e = ctx.Err(); e != nil {
				p.Message = "Verification stopped; files are unchanged"
				return e
			}
			p.Message = fmt.Sprintf("Verifying %d of %d managed files", offset+1, page.Total)
			publish(p)
			f, e := l.Root.Open(i.Path)
			if e != nil {
				p.Message = e.Error()
				return e
			}
			h, n, e := hashReader(&contextReader{ctx: ctx, r: f})
			f.Close()
			if e != nil {
				p.Message = e.Error()
				return e
			}
			if h != i.ID || n != i.Size {
				e = fmt.Errorf("verification failed: %s", i.Path)
				p.Message = e.Error()
				return e
			}
			offset++
		}
	}
}
