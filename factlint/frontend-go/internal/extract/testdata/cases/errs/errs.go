// Package errs calls the method of the builtin interface error, which no
// package declares.
package errs

func Message(err error) string { return err.Error() }

func Later(err error) func() string { return err.Error }

// Failure is an error of its own.
type Failure struct{}

func (Failure) Error() string { return "failed" }

// Direct calls the method of the type, not that of the interface.
func Direct(f Failure) string { return f.Error() }

// Held calls it through error: which type the value has is not known.
func Held() string { return Message(Failure{}) }
