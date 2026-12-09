package cfg

// PrintOption used during a Print operation.
type PrintOption func(*printOptions)

// WithCancel allows clients to supply a cancel,
// overriding the default to generate a new one.
func WithNoFormatting() PrintOption {
	return func(b *printOptions) {
		b.noFormatting = true
	}
}

func buildPrintOptions(all ...PrintOption) printOptions {
	opt := printOptions{}
	for _, o := range all {
		o(&opt)
	}
	return opt
}

type printOptions struct {
	noFormatting bool
}
