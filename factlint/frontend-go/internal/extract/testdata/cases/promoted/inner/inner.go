package inner

type T struct{}

func (*T) m() {}

func (t *T) Run() { t.m() }
