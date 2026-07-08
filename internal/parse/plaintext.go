package parse

type PlaintextCodec struct{}

func (c *PlaintextCodec) Meta(raw []byte) LineMeta {
	return LineMeta{}
}

func (c *PlaintextCodec) Field(raw []byte, key string) ([]byte, bool) {
	return nil, false
}
