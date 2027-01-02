package ui

import (
	"errors"
	"reflect"
	"sync/atomic"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/designersurface"
	"github.com/NetMoose/Golphi/internal/uithread"
)

// Component is an experimental sealed role; third-party implementations are unsupported.
type Component interface {
	Owner() Component
	Destroy()
	Destroyed() bool
	componentIdentity() *component
}

// Control is a visual child with geometry relative to its parent.
type Control interface {
	Component
	Parent() Container
	SetParent(Container) error
	Constraints() Constraints
	SetConstraints(Constraints) error
	HorizontalAlignment() Justify
	SetHorizontalAlignment(Justify) error
	VerticalAlignment() Justify
	SetVerticalAlignment(Justify) error
	Align() Align
	SetAlign(Align) error
	LayoutIndex() int
	SetLayoutIndex(int) error
	LayoutBefore(Control) error
	LayoutAfter(Control) error
	Margins() (left, top, right, bottom int)
	SetMargins(left, top, right, bottom int) error
	Left() int
	Top() int
	Width() int
	Height() int
	SetLeft(int) error
	SetTop(int) error
	SetWidth(int) error
	SetHeight(int) error
	Bounds() (x, y, width, height int)
	SetBounds(x, y, width, height int) error
	Anchors() Anchors
	SetAnchors(Anchors) error
	Visible() bool
	SetVisible(bool) error
	ZIndex() int
	SetZIndex(index int) error
	BringToFront() error
	SendToBack() error
	MoveAbove(other Control) error
	MoveBelow(other Control) error
}

// Container is the experimental visual-parent role implemented by Form and Panel.
type Container interface {
	Component
	ClientSize() (width, height int)
	Padding() (left, top, right, bottom int)
	SetPadding(left, top, right, bottom int) error
	ContentRect() (x, y, width, height int)
	SetOnResize(func())
	ControlCount() int
	Control(index int) Control
	Controls() []Control
	containerRole()
}

// Form — логическая форма и владелец контролов экспериментального MVP.
// Создание формы не обращается к оконной системе.
type Form struct {
	resizable bool
	minimum   backend.Bounds
	component
	formClose
}

// Panel is a logical visual container without text or caption properties.
// Native rendering depends on backend support.
type Panel struct{ visual }

func (*Form) containerRole()  {}
func (*Panel) containerRole() {}

// Edit — однострочное поле ввода.
type Edit struct{ control }

// Button — кнопка.
type Button struct{ control }

// Label — текстовая метка.
type Label struct{ control }

var nextComponentOrder uint64

type component struct {
	placement
	laidOut       bool
	hidden        bool
	hiddenContent backend.Bounds // parent content at the last layout before hiding
	order         uint64
	kind          backend.Kind
	owner         Component
	parent        Container
	owned         map[*component]struct{}
	layoutOrder   []*component
	clip          *backend.Bounds
	children      []*component // direct visual children, rear to front
	public        Control      // original concrete instance for visual children
	text          string
	canvas        *designersurface.Surface
	controlState  backend.ControlState
	// savedInput belongs to logical preparation/detachment, never live peers.
	savedInput *backend.InputState
	// Native parent at logical destruction, while the peer awaits callback-safe release.
	releaseParent backend.Peer
	eventState
	resizeState
	bounds backend.Bounds
	// started is latched by Run before native initialization for every participant.
	started   bool
	destroyed atomic.Bool
	// form is set only for forms; graph edges refer to component identities.
	form *Form
}

type visual struct{ component }
type control struct{ visual }

func (c *component) componentIdentity() *component { return c }

// NewForm создаёт логическую форму без native-ресурсов.
func NewForm() *Form {
	guardPreparationThread()
	f := &Form{}
	f.bounds = backend.Bounds{Width: 400, Height: 180}
	nextComponentOrder++
	f.order = nextComponentOrder
	f.kind, f.form = backend.Form, f
	return f
}

// NewEdit создаёт логическое поле с владельцем, но без визуального Parent.
// Во время Run конструкторы Edit/Button/Label/Panel требуют UI-поток и не
// создают native-ресурсов.
func NewEdit(owner Component) *Edit {
	e := &Edit{}
	e.initVisual(e, owner, backend.Edit)
	return e
}

// NewButton создаёт кнопку с владельцем, но без визуального Parent.
func NewButton(owner Component) *Button {
	b := &Button{}
	b.initVisual(b, owner, backend.Button)
	return b
}

// NewLabel создаёт метку с владельцем, но без визуального Parent.
func NewLabel(owner Component) *Label {
	l := &Label{}
	l.initVisual(l, owner, backend.Label)
	return l
}

// NewPanel creates a logical container with an immutable owner and no Parent.
func NewPanel(owner Component) *Panel {
	p := &Panel{}
	p.initVisual(p, owner, backend.Panel)
	return p
}

func (c *visual) initVisual(self Control, owner Component, kind backend.Kind) {
	c.public = self
	c.init(owner, kind)
}

func (c *component) init(owner Component, kind backend.Kind) {
	if owner == nil || reflect.ValueOf(owner).IsNil() {
		panic("ui: nil owner")
	}
	guardPreparationThread()
	owner.componentIdentity().guardAlive()
	nextComponentOrder++
	c.order = nextComponentOrder
	c.owner, c.kind = owner, kind
	c.bounds = backend.Bounds{Width: 120, Height: 28}
	c.baseBounds = c.bounds
	c.anchors = AnchorLeft | AnchorTop
	o := owner.componentIdentity()
	if o.owned == nil {
		o.owned = make(map[*component]struct{})
	}
	o.owned[c] = struct{}{}
	if root := c.ownerRoot(); root != nil {
		if r, ok := root.runtime.(*application); ok {
			r.participants = append(r.participants, c)
			c.runtime = r
		}
	}
}

// ownerRoot follows immutable ownership, independently of visual attachment.
func (c *component) ownerRoot() *Form {
	for c.owner != nil {
		c = c.owner.componentIdentity()
	}
	return c.form
}

func (c *component) guardAlive() {
	if c.Destroyed() {
		panic("ui: operation on destroyed component")
	}
}

// Title возвращает заголовок формы.
func (f *Form) Title() string { f.guardAlive(); return f.text }

// SetTitle задаёт заголовок формы.
func (f *Form) SetTitle(title string) { f.guardAlive(); f.setText(title) }

// Owner возвращает неизменяемого владельца или nil для корневой Form.
func (c *component) Owner() Component { c.guardAlive(); return c.owner }

// Parent возвращает визуальный контейнер или nil.
func (c *visual) Parent() Container { c.guardAlive(); return c.parent }

// Text возвращает подготовленный текст контрола.
func (c *control) Text() string { c.guardAlive(); return c.text }

// SetText задаёт текст контрола.
func (c *control) SetText(text string) { c.guardAlive(); c.setText(text) }

// SetParent changes the visual parent synchronously. During Run it requires
// the UI thread and backend transaction support; the same Parent is a no-op.
// nil отсоединяет контрол, сохраняя его состояние.
// An ordinary failure preserves links and properties. Failed native restoration
// stops the runtime and is also reported by Run.
func (c *visual) SetParent(parent Container) error {
	c.guardAlive()
	guardPreparationThread()
	if c.ownerRoot().closing {
		return errClosing
	}
	if parent != nil && reflect.ValueOf(parent).IsNil() {
		parent = nil
	}
	if parent != nil && parent.componentIdentity().Destroyed() {
		return errors.New("ui: parent is destroyed")
	}
	if parent != nil {
		p := parent.componentIdentity()
		if p == &c.component {
			return errors.New("ui: component cannot parent itself")
		}
		for ancestor := p; ancestor != nil; {
			if ancestor == &c.component {
				return errors.New("ui: parent cycle")
			}
			if ancestor.parent == nil {
				break
			}
			ancestor = ancestor.parent.componentIdentity()
		}
		if c.ownerRoot() != p.ownerRoot() {
			return errors.New("ui: parent belongs to a different form")
		}
	}
	if c.parent == parent {
		return nil
	}
	if root := c.ownerRoot(); runActive.Load() && root.started &&
		(c.attached() || (parent != nil && parent.componentIdentity().attached())) {
		if r, ok := root.runtime.(*application); ok {
			return r.setParent(&c.component, parent)
		}
		return errors.New("ui: form runtime is unavailable")
	}
	basis := c.manualRequest()
	plan := planTransfer(&c.component, parent)
	c.unlink()
	c.parent = parent
	if parent == nil {
		c.clip = nil
		c.cancelTextNotification()
	} else {
		p := parent.componentIdentity()
		p.children = append(p.children, &c.component)
		p.layoutOrder = append(p.layoutOrder, &c.component)
	}
	publishGeometry(plan, nil)
	c.baseBounds = basis
	c.rebase()
	return nil
}

// Destroyed безопасен после Destroy и возвращает логическое состояние.
func (c *component) Destroyed() bool { return c.destroyed.Load() }

// Destroy немедленно уничтожает компонент, его owned-компоненты и визуальных
// потомков. Повторный вызов безопасен, включая пересечения двух деревьев.
func (c *component) Destroy() {
	if c.Destroyed() {
		return
	}
	affected := map[*component]bool{}
	c.destroyInto(affected)
	var live []geometryStep
	var r *application
	for _, s := range planContainers(affected, nil) {
		if app, ok := s.c.runtime.(*application); ok && app.peers[s.c] != 0 {
			r = app
			live = append(live, s)
		} else {
			s.c.bounds, s.c.clip = s.next, s.clip
		}
	}
	if r != nil && r.eventsRunning() {
		if err := r.applyLayout(live, nil); err != nil && !r.failed {
			r.failLayout(errors.Join(errors.New("ui: reflow after destruction"), err))
		}
	}
}

func (c *component) destroyInto(affected map[*component]bool) {
	if c.Destroyed() {
		return
	}
	if c.parent != nil && c.align != AlignNone && !c.hidden {
		affected[c.parent.componentIdentity()] = true
	}
	c.destroyed.Store(true)
	c.cancelTextNotification()
	if r, ok := c.runtime.(interface{ componentDestroyed(*component) }); ok {
		r.componentDestroyed(c)
	}
	if c.owner != nil {
		delete(c.owner.componentIdentity().owned, c)
	}
	c.unlink()
	c.owner, c.parent = nil, nil
	for child := range c.owned {
		child.destroyInto(affected)
	}
	for len(c.children) > 0 {
		c.children[len(c.children)-1].destroyInto(affected)
	}
}

// This guard is deliberately scoped to logical constructors and preparation
// setters. Other APIs retain their existing threading contract.
func guardPreparationThread() {
	if runActive.Load() && !uithread.IsUI() {
		panic("ui: operation requires the UI thread during Run")
	}
}

// attached follows the entire visual chain, independently of immutable Owner.
func (c *component) attached() bool {
	for c != nil {
		if c.form != nil {
			return true
		}
		if c.parent == nil {
			return false
		}
		c = c.parent.componentIdentity()
	}
	return false
}
