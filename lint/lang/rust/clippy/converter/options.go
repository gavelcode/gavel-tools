package converter

type settings struct {
	defaults Levels
	notes    []string
}

type Option func(*settings)

func WithDefaultLevels(defaults Levels) Option {
	return func(chosen *settings) { chosen.defaults = defaults }
}

func WithNotes(notes ...string) Option {
	return func(chosen *settings) { chosen.notes = append(chosen.notes, notes...) }
}
