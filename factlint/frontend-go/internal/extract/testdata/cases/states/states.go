// Package states writes the fields of a type with constants in each way the
// front-end reads, and reads them in ways that are no writes.
package states

type Status int

const (
	Init Status = iota + 1
	Ready
	Done
	Last = Done
)

type Order struct {
	Status Status
	Name   string
}

// Request carries a status to another field.
type Request struct{ Status *Status }

// Copy has the fields of Order, which are Order's.
type Copy Order

func Assign(o *Order) { o.Status = Ready }

func Literal() Order { return Order{Status: Init} }

func Positional() Order { return Order{Ready, "positional"} }

// The literal 2 is Ready; 3 is Done and Last.
func Literals(o *Order) {
	o.Status = Status(2)
	o.Status = 3
}

func Closure(o *Order) {
	func() { o.Status = Done }()
}

func Unknown(o *Order, s Status, r Request) {
	o.Status = s
	o.Status++
	o.Status = *r.Status
	r.Status = &s
	*r.Status = Init
	r.Status = nil
}

func Copied(c *Copy) { c.Status = Init }

// Reads and comparisons are no writes.
func Reads(o Order) bool { return o.Status == Ready || Done == o.Status }

var initial = Order{Status: Init}

// Kind is held by a field that nothing writes; Level by no field.
type Kind string

const Big Kind = "big"

type Job struct{ Kind Kind }

type Level int

const Low Level = 1
