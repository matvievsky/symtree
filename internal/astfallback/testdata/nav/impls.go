package nav

type full struct{}

func (full) A() error    { return nil }
func (full) B(x int) int { return x }

type ptrImpl struct{}

func (p *ptrImpl) A() error    { return nil }
func (p *ptrImpl) B(x int) int { return x }

type partial struct{}

func (partial) A() error { return nil }

type wrongSig struct{}

func (wrongSig) A() error       { return nil }
func (wrongSig) B(x string) int { return 0 }
