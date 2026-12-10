package lines

import "cases/mw"

func Approved() {
	//factlint:allow no-capture until=2027-01-31 by=reviewer reason=stands alone, covers the next line
	mw.CaptureBody(nil)
}

func Moved() {
//line lines.go:7
	mw.CaptureBody(nil)
}

func Trailing() {
	_ = 1 //factlint:allow no-capture until=2027-01-31 by=reviewer reason=trails code, covers its own line
	mw.CaptureBody(nil)
}

func Twice() { mw.CaptureBody(mw.CaptureBody(nil)) }

func pair(a, b func(mw.Handler) mw.Handler) {}

func TwoRefs() { pair(mw.CaptureBody, mw.CaptureBody) }

func RefsOnTwoLines() {
	pair(mw.CaptureBody,
		mw.CaptureBody)
}

func Assigned() {
	f := mw.CaptureBody
	pair(f,
		f)
}

var registered = mw.CaptureBody

func Registered() func(mw.Handler) mw.Handler { return registered }

func Several() {
	//factlint:allow no-capture count=2 until=2027-01-31 by=reviewer reason=two uses on the next line
	mw.CaptureBody(mw.CaptureBody(nil))
}

func local(next mw.Handler) mw.Handler { return next }

// Each function below writes the name once without calling it.
func CallAndRef() {
	pair(mw.CaptureBody, nil)
	mw.CaptureBody(nil)
	pair(local, nil)
	local(nil)
	(mw.CaptureBody)(nil)
}

func Literal() func() {
	pair(mw.CaptureBody, nil)
	return func() {
		pair(mw.CaptureBody, nil)
	}
}

func seqOf(func(mw.Handler) mw.Handler) func(func(int) bool) { return func(func(int) bool) {} }

func Ranged() {
	for range seqOf(mw.CaptureBody) {
		pair(mw.CaptureBody, nil)
	}
}
