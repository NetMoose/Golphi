package backend

type MessageKind uint8

const (
	MessageInfo MessageKind = iota
	MessageWarning
	MessageError
	MessageQuestion
)

type DialogResult uint8

const (
	DialogOK DialogResult = iota + 1
	DialogCancel
	DialogYes
	DialogNo
	DialogSave
	DialogDiscard
)

// MessageOptions contains the validated choices in display order.
type MessageOptions struct {
	Title, Message, Detail string
	Kind                   MessageKind
	Choices                []DialogResult
	DefaultButton          DialogResult
}

// Messenger completes on the UI thread. Destroying the owner drops the request.
type Messenger interface {
	ShowMessage(Peer, MessageOptions, func(DialogResult, error)) error
}
