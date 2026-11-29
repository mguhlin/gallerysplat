//go:build ignore

// Synthetic-only UI test host. Not compiled into shipped applications.
package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"gallerysplat/internal/desktop"
	"gallerysplat/internal/library"
	"image"
	"image/color"
	"image/jpeg"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
)

func main() {
	if len(os.Args) != 2 {
		panic("provide a synthetic media source")
	}
	tmp, e := os.MkdirTemp("", "gallerysplat-ui-qa-")
	if e != nil {
		panic(e)
	}
	defer os.RemoveAll(tmp)
	l, e := library.Open(tmp)
	if e != nil {
		panic(e)
	}
	defer l.Close()
	if names := os.Getenv("GALLERYSPLAT_QA_HINTS"); names != "" {
		if e = l.SetNameHints(strings.Split(names, ",")); e != nil {
			panic(e)
		}
	}
	if _, e = l.Import(context.Background(), os.Args[1], nil); e != nil {
		panic(e)
	}
	n, _ := strconv.Atoi(os.Getenv("GALLERYSPLAT_QA_CATALOG"))
	if n < 0 || n > 3000 {
		panic("synthetic catalog limit")
	}
	if n > 0 {
		tx, e := l.DB.Begin()
		if e != nil {
			panic(e)
		}
		for i := 0; i < n; i++ {
			id := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("synthetic-%d", i))))
			name := fmt.Sprintf("Album %02d - Memory %04d", i%20, i)
			path := fmt.Sprintf("media/2020/Album%02d/%s.jpg", i%20, id)
			if _, e = tx.Exec("INSERT INTO media(id,name,path,kind,year,date_source,size) VALUES(?,?,?,'photo',2020,'synthetic',1)", id, name, path); e != nil {
				panic(e)
			}
			im := image.NewRGBA(image.Rect(0, 0, 200, 150))
			for y := 0; y < 150; y++ {
				for x := 0; x < 200; x++ {
					im.SetRGBA(x, y, color.RGBA{uint8(80 + i%150), uint8(100 + x/3), uint8(100 + y/2), 255})
				}
			}
			f, e := os.Create(filepath.Join(tmp, "thumbs", id+".jpg"))
			if e != nil {
				panic(e)
			}
			if e = jpeg.Encode(f, im, nil); e != nil {
				panic(e)
			}
			f.Close()
		}
		if e = tx.Commit(); e != nil {
			panic(e)
		}
	}
	s := desktop.New(l)
	defer s.Close()
	if output := os.Getenv("GALLERYSPLAT_QA_OUTPUT"); output != "" {
		s.SaveGallery = func() (string, error) { return output, nil }
	}
	if output := os.Getenv("GALLERYSPLAT_QA_PDF"); output != "" {
		s.SavePDF = func() (string, error) { return output, nil }
	}
	s.OpenLink = func(link string) error { fmt.Println("QA external link:", link); return nil }
	s.Pick = func() (string, error) { return os.Args[1], nil }
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		panic(e)
	}
	handler := s.Handler()
	server := http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-GallerySplat-QA", "synthetic-only")
		handler.ServeHTTP(w, r)
	})}
	fmt.Println("http://" + ln.Addr().String())
	go server.Serve(ln)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	<-ctx.Done()
	server.Close()
}
