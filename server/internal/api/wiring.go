package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/Humbarrt/kicker/server/internal/modules"
	"github.com/Humbarrt/kicker/server/internal/protocol"
	"github.com/Humbarrt/kicker/server/internal/release"
	"github.com/Humbarrt/kicker/server/internal/wiring"
)

// WiringView is what the wiring editor needs (spec 11 §6).
type WiringView struct {
	// Wiring is what the module has now (nil while it is offline or can't be asked).
	Wiring *protocol.WiringData `json:"wiring"`
	Error  string               `json:"error,omitempty"`
	// Remembered is the last wiring the kicker saw on it.
	Remembered *wiring.Remembered `json:"remembered"`
	// Components it can be wired with, and its board's pins (nil: unknown to this kicker).
	Components []release.Component `json:"components"`
	Board      *release.Board      `json:"board"`
}

// wiringSpec finds the components and the board for a module: from the release of the
// repository it belongs to, else (kicker's own generic firmware) from the tables built in.
func (o Options) wiringSpec(ctx context.Context, m modules.ModuleInfo) ([]release.Component, *release.Board) {
	var comps []release.Component
	var board *release.Board
	if o.Repos != nil {
		if snap, err := o.Repos.Snapshot(ctx); err == nil {
			if e, _, ok := snap.Module(m.Manifest); ok && e.Manifest != nil {
				for _, c := range e.Manifest.Components {
					if c.FW == m.Firmware {
						comps = append(comps, c)
					}
				}
				if b, ok := e.Manifest.Boards[m.Hardware]; ok {
					board = &b
				}
			}
		}
	}
	if m.Manifest == wiring.GenericManifest && m.Firmware == wiring.GenericFirmware {
		if len(comps) == 0 {
			comps = wiring.Components
		}
		if board == nil {
			if b, ok := wiring.Boards[m.Hardware]; ok {
				board = &b
			}
		}
	}
	if comps == nil {
		comps = []release.Component{}
	}
	return comps, board
}

func (o Options) moduleInfo(uid string) (modules.ModuleInfo, bool) {
	i := slices.IndexFunc(o.Modules.Modules(), func(m modules.ModuleInfo) bool { return m.UID == uid })
	if i < 0 {
		return modules.ModuleInfo{}, false
	}
	return o.Modules.Modules()[i], true
}

func wiringError(c *gin.Context, err error) {
	var refused *modules.WiringRefused
	var bad *wiring.Error
	switch {
	case errors.As(err, &bad):
		fail(c, http.StatusBadRequest, string(bad.Code), bad.Msg)
	case errors.As(err, &refused):
		fail(c, http.StatusBadRequest, string(refused.Code), refused.Msg)
	case errors.Is(err, modules.ErrNotWireable):
		fail(c, http.StatusConflict, "not_wireable", err.Error())
	default:
		moduleError(c, err)
	}
}

// summary is a wiring in one line for the audit log: "home: goal_gate in=2; away: …".
func summary(w protocol.WiringData) string {
	if len(w.C) == 0 {
		return "(nothing)"
	}
	parts := make([]string, 0, len(w.C))
	for _, e := range w.C {
		pins := make([]string, 0, len(e.Pins))
		for name, gpio := range e.Pins {
			pins = append(pins, fmt.Sprintf("%s=%d", name, gpio))
		}
		slices.Sort(pins)
		parts = append(parts, e.I+": "+e.Type+" "+strings.Join(pins, " "))
	}
	return strings.Join(parts, "; ")
}

// wiringRoutes: the wiring editor (admins, spec 11 §6).
func (o Options) wiringRoutes(admin *gin.RouterGroup) {
	h := o.Modules
	admin.GET("/:uid/wiring", func(c *gin.Context) {
		ctx := c.Request.Context()
		m, ok := o.moduleInfo(c.Param("uid"))
		if !ok {
			moduleError(c, modules.ErrUnknownModule)
			return
		}
		if !m.Wireable {
			wiringError(c, modules.ErrNotWireable)
			return
		}
		var v WiringView
		v.Components, v.Board = o.wiringSpec(ctx, m)
		if w, err := h.Wiring(ctx, m.UID); err != nil {
			v.Error = err.Error()
		} else {
			v.Wiring = &w
			if o.Wirings != nil {
				_ = o.Wirings.Remember(ctx, m.UID, w)
			}
		}
		if o.Wirings != nil {
			if r, ok, err := o.Wirings.Get(ctx, m.UID); err == nil && ok {
				v.Remembered = &r
			}
		}
		c.JSON(http.StatusOK, v)
	})

	set := func(c *gin.Context, w protocol.WiringData, action string) {
		ctx := c.Request.Context()
		m, ok := o.moduleInfo(c.Param("uid"))
		if !ok {
			moduleError(c, modules.ErrUnknownModule)
			return
		}
		if !m.Wireable {
			wiringError(c, modules.ErrNotWireable)
			return
		}
		if w.C == nil {
			w.C = []protocol.WiringEntry{}
		}
		// checked here first, with the same rules as the firmware (a clearer message, and nothing
		// is sent that the module would refuse)
		if comps, board := o.wiringSpec(ctx, m); board != nil {
			if err := wiring.Check(w, comps, m.Firmware, *board); err != nil {
				wiringError(c, err)
				return
			}
		}
		if err := h.SetWiring(ctx, m.UID, w); err != nil {
			wiringError(c, err)
			return
		}
		o.audit(c, action, m.UID, summary(w))
		c.Status(http.StatusNoContent)
	}
	admin.PUT("/:uid/wiring", func(c *gin.Context) {
		var w protocol.WiringData
		if !bind(c, &w) {
			return
		}
		set(c, w, "module_wiring")
	})
	admin.POST("/:uid/wiring/restore", func(c *gin.Context) {
		if o.Wirings == nil {
			fail(c, http.StatusNotFound, "not_found", "nothing remembered")
			return
		}
		r, ok, err := o.Wirings.Get(c.Request.Context(), c.Param("uid"))
		if err != nil || !ok {
			fail(c, http.StatusNotFound, "not_found", "no wiring remembered for this module")
			return
		}
		set(c, protocol.WiringData{C: r.C}, "module_wiring_restored")
	})
}
