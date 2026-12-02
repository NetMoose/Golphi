package backend

// FileDialogOptions are passed to drivers supporting native file selection.
type FileDialogOptions struct {
	Title, InitialPath, FilterName string
	Patterns                       []string
}

// FileChooser is an optional Driver capability. A successful request delivers
// its result asynchronously on the UI thread. The empty path with no error
// denotes cancellation. Quit abandons any pending result.
type FileChooser interface {
	ChooseFile(parent Peer, save bool, options FileDialogOptions, done func(string, error)) error
}
