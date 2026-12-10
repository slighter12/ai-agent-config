// Package edges writes one use of each kind the facts tell apart.
package edges

type Doer interface{ Do(int8) }

type impl struct{}

func (impl) Do(int8) {}

type T struct{}

func (T) M(int8) {}

func target(int16) {}

func StaticCall() { target(1) }

func Ref() func(int16) { return target }

func MethodValue(t T) func(int8) { return t.M }

func MethodExpr() func(T, int8) { return T.M }

func MethodExprCall(t T) { T.M(t, 1) }

func InterfaceCall(d Doer) { d.Do(1) }

func InterfaceMethodValue(d Doer) func(int8) { return d.Do }

func InterfaceMethodValueAgain(d Doer) func(int8) { return d.Do }

func InterfaceMethodExpr() func(Doer, int8) { return Doer.Do }

func Convert() Doer { return impl{} }

func FuncValue(f func(int16)) { f(1) }

func Generic[E any](e E) { target(1) }

func Instance() { Generic(1) }

// Neither is ever instantiated: only the generic body says what it calls.
func OriginInterfaceCall[E any](d Doer) { d.Do(1) }

func OriginConstraintCall[E Doer](e E) { e.Do(1) }

func Dynamic(d Doer, f func(int16)) { d.Do(1); f(1); d.Do(2) }

func NoCallee(f func(complex64)) { f(1) }

// A function whose name only starts like that of an initializer.
func initial(int16) {}

func CallsInitial() { initial(1) }

// Both name the method of the interface, each at its own place.
func InterfaceBoth(d Doer) (func(int8), func(Doer, int8)) { return d.Do, Doer.Do }

// A function literal in a generic body is written once, with that body.
func GenericLiteral[E any](e E) func(int32) { return func(int32) { target(1) } }

func InstanceLiteral() { GenericLiteral(1) }

type Runner interface{ Run(int8) }

type runs struct{}

func (runs) Run(int8) {}

func each[E Runner](e E) { e.Run(1) }

// Two types of one name make two instances of each of one name: one calls
// a method it knows, the other calls through an interface.
func LocalStruct() {
	type local struct{ runs }
	each(local{})
}

func LocalInterface(r Runner) {
	type local interface{ Runner }
	each[local](r)
}
