package mocks

type Saver struct{ SaveFunc func(string) error }

func (m *Saver) Save(key string) error { return m.SaveFunc(key) }
