//go:build linux && amd64

package gtk4

import (
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/NetMoose/Golphi/internal/backend"
	"github.com/NetMoose/Golphi/internal/designersurface"
	"github.com/ebitengine/purego"
)

type designerAPI struct {
	areaNew, gestureNew       func() uintptr
	setDraw                   func(uintptr, uintptr, uintptr, uintptr)
	addController             func(uintptr, uintptr)
	setButton                 func(uintptr, uint32)
	queueDraw                 func(uintptr)
	rgb                       func(uintptr, float64, float64, float64)
	rectangle                 func(uintptr, float64, float64, float64, float64)
	moveTo                    func(uintptr, float64, float64)
	fontSize, lineWidth       func(uintptr, float64)
	save, restore, clip       func(uintptr)
	fill, fillPreserve, paint func(uintptr)
	stroke                    func(uintptr)
	showText                  func(uintptr, string)
}

func (a *designerAPI) load(lib uintptr) error {
	for _, f := range []struct {
		dest any
		name string
	}{
		{&a.areaNew, "gtk_drawing_area_new"},
		{&a.gestureNew, "gtk_gesture_drag_new"},
		{&a.setDraw, "gtk_drawing_area_set_draw_func"},
		{&a.addController, "gtk_widget_add_controller"},
		{&a.setButton, "gtk_gesture_single_set_button"},
		{&a.queueDraw, "gtk_widget_queue_draw"},
		{&a.rgb, "cairo_set_source_rgb"},
		{&a.rectangle, "cairo_rectangle"},
		{&a.moveTo, "cairo_move_to"},
		{&a.fontSize, "cairo_set_font_size"},
		{&a.lineWidth, "cairo_set_line_width"},
		{&a.save, "cairo_save"},
		{&a.restore, "cairo_restore"},
		{&a.clip, "cairo_clip"},
		{&a.fill, "cairo_fill"},
		{&a.fillPreserve, "cairo_fill_preserve"},
		{&a.paint, "cairo_paint"},
		{&a.stroke, "cairo_stroke"},
		{&a.showText, "cairo_show_text"},
	} {
		symbol, err := purego.Dlsym(lib, f.name)
		if err != nil {
			return fmt.Errorf("GTK designer canvas: %s: %w", f.name, err)
		}
		purego.RegisterFunc(f.dest, symbol)
	}
	return nil
}

type nativeDesignerSurface struct {
	api            designerAPI
	d              *driver
	surface        *designersurface.Surface
	area, gesture  uintptr
	signals        [3]uint64
	token          uintptr
	startX, startY float64
	dragging       bool
}

var designerRegistry sync.Map // token -> *nativeDesignerSurface

var designerCallbacks struct {
	sync.Once
	draw, start, move, end uintptr
}

// AttachDesignerSurface is an optional driver method for the designer. It
// attaches privately to a dedicated Panel during ordinary startup.
func (d *driver) AttachDesignerSurface(id backend.Peer, surface *designersurface.Surface) error {
	p, err := d.lookup(id)
	if err != nil {
		return err
	}
	if p.kind != backend.Panel || p.canvas != nil {
		return errors.New("GTK designer requires a dedicated panel")
	}
	c := &nativeDesignerSurface{d: d, surface: surface}
	if err := c.api.load(d.library); err != nil {
		return err
	}
	c.area = c.api.areaNew()
	if c.area == 0 {
		return errors.New("GTK designer drawing area creation failed")
	}
	d.api.refSink(c.area)
	defer d.api.unref(c.area) // gtk_fixed_put takes its own reference
	c.gesture = c.api.gestureNew()
	if c.gesture == 0 {
		return errors.New("GTK designer drag gesture creation failed")
	}
	c.api.setButton(c.gesture, 1)
	c.api.addController(c.area, c.gesture)

	designerCallbacks.Do(func() {
		designerCallbacks.draw = purego.NewCallback(designerDraw)
		designerCallbacks.start = purego.NewCallback(designerDragStart)
		designerCallbacks.move = purego.NewCallback(designerDragMove)
		designerCallbacks.end = purego.NewCallback(designerDragEnd)
	})
	c.token = uintptr(sequence.Add(1))
	designerRegistry.Store(c.token, c)
	c.api.setDraw(c.area, designerCallbacks.draw, c.token, 0)
	for i, s := range []struct {
		name string
		fn   uintptr
	}{
		{"drag-begin", designerCallbacks.start},
		{"drag-update", designerCallbacks.move},
		{"drag-end", designerCallbacks.end},
	} {
		c.signals[i] = d.api.connect(c.gesture, s.name, s.fn, c.token, 0, 0)
		if c.signals[i] == 0 {
			c.close()
			return fmt.Errorf("GTK designer: cannot connect %s", s.name)
		}
	}
	d.api.size(c.area, int32(p.bounds.Width), int32(p.bounds.Height))
	d.api.put(p.fixed, c.area, 0, 0)
	p.canvas = c
	surface.SetRedraw(c.redraw)
	return nil
}

func (c *nativeDesignerSurface) disable() {
	designerRegistry.Delete(c.token)
	c.token = 0
	c.surface.SetRedraw(nil)
}

func (c *nativeDesignerSurface) close() {
	c.disable()
	c.api.setDraw(c.area, 0, 0, 0)
	for _, id := range c.signals {
		if id != 0 {
			c.d.api.disconnect(c.gesture, id)
		}
	}
}

func (c *nativeDesignerSurface) redraw() {
	if c.token != 0 && !c.d.quit {
		c.api.queueDraw(c.area)
	}
}

func designerCallback(token uintptr, fn func(*nativeDesignerSurface)) {
	value, ok := designerRegistry.Load(token)
	if !ok {
		return
	}
	c := value.(*nativeDesignerSurface)
	d := c.d
	if d.failure != nil || d.quit || d.fenced {
		return
	}
	p := backend.Capture(func() {
		d.callbackDepth++
		defer func() { d.callbackDepth-- }()
		fn(c)
	})
	if p != nil {
		d.latch(p)
	}
}

func designerDraw(_ uintptr, cr uintptr, w, h int32, token uintptr) {
	designerCallback(token, func(c *nativeDesignerSurface) {
		a := &c.api
		a.rgb(cr, .89, .91, .94)
		a.paint(cr)
		for _, box := range c.surface.Scene(int(w), int(h)) {
			a.drawBox(cr, box)
		}
	})
}

func (a *designerAPI) drawBox(cr uintptr, b designersurface.Box) {
	rectangle := func(r designersurface.Rect) {
		a.rectangle(cr, float64(r.X), float64(r.Y), float64(r.Width), float64(r.Height))
	}
	a.save(cr)
	defer a.restore(cr)
	if b.Clip != nil {
		rectangle(*b.Clip)
		a.clip(cr)
	}
	rectangle(b.Rect)
	a.rgb(cr, .97, .98, 1)
	a.fillPreserve(cr)
	a.lineWidth(cr, 1)
	if b.Selected {
		a.rgb(cr, .12, .32, .72)
		a.lineWidth(cr, 2)
	} else {
		a.rgb(cr, .39, .44, .54)
	}
	a.stroke(cr)
	rectangle(b.Rect)
	a.clip(cr)
	if b.Selected {
		a.rectangle(cr, float64(b.X+b.Width)-8, float64(b.Y+b.Height)-8, 8, 8)
		a.fill(cr)
	}
	a.rgb(cr, .10, .16, .25)
	a.fontSize(cr, 12)
	a.moveTo(cr, float64(b.X)+5, float64(b.Y)+15)
	a.showText(cr, b.Label)
}

func designerDragStart(_ uintptr, x, y float64, token uintptr) {
	designerCallback(token, func(c *nativeDesignerSurface) {
		c.startX, c.startY, c.dragging = x, y, true
		if fn := c.surface.DragStart; fn != nil {
			fn(int(math.Round(x)), int(math.Round(y)))
		}
		c.redraw()
	})
}

func designerDragMove(_ uintptr, dx, dy float64, token uintptr) {
	designerCallback(token, func(c *nativeDesignerSurface) {
		if c.dragging {
			c.pointer(c.surface.DragMove, dx, dy)
		}
	})
}

func designerDragEnd(_ uintptr, dx, dy float64, token uintptr) {
	designerCallback(token, func(c *nativeDesignerSurface) {
		if c.dragging {
			c.dragging = false
			c.pointer(c.surface.DragEnd, dx, dy)
		}
	})
}

func (c *nativeDesignerSurface) pointer(fn func(x, y int), dx, dy float64) {
	if fn != nil {
		fn(int(math.Round(c.startX+dx)), int(math.Round(c.startY+dy)))
	}
	c.redraw()
}
