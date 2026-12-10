package mw

type Handler func() error

func CaptureBody(next Handler) Handler { return next }
