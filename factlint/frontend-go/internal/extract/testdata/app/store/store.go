package store

type Mem struct{}

func (*Mem) Save(key string) error { return audit(key) }

func audit(string) error { return nil }
