package worker

import (
	"app/mw"
	"app/store"
)

type Saver interface{ Save(key string) error }

type Server struct {
	saver Saver
	hook  func(int, int, string) bool
	uses  []mw.Handler
}

func NewServer() *Server {
	s := &Server{saver: &store.Mem{}}
	s.setup()
	run(s.tick)
	return s
}

func (s *Server) use(...func(mw.Handler) mw.Handler) {}

func (s *Server) setup() {
	//factlint:allow worker-no-body-capture until=2027-01-31 by=reviewer reason=kept until the log sanitizer ships
	s.use(mw.CaptureBody)
	_ = s.saver.Save("k")
	go func() { background() }()
	s.hook(1, 2, "x")
	run(s.tick)
}

func (s *Server) tick() error { return nil }

func run(h mw.Handler) { _ = h() }

func background() {}
