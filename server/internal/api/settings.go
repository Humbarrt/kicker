package api

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/Humbarrt/kicker/server/internal/displays"
	"github.com/Humbarrt/kicker/server/internal/table"
)

// TableSettingsView is GET/PUT /api/settings/table: the table settings (spec 02 §13, D17) and
// the current preset (onboarding step 6 "game defaults").
type TableSettingsView struct {
	table.Settings
	CurrentPresetID int64 `json:"current_preset_id"`
}

func (o Options) settingsRoutes(api *gin.RouterGroup) {
	t := o.Table
	g := api.Group("/settings", RequireAdmin)
	g.GET("/table", func(c *gin.Context) {
		p, err := t.CurrentPreset(c.Request.Context())
		if err != nil {
			engineError(c, err)
			return
		}
		c.JSON(http.StatusOK, TableSettingsView{Settings: t.Settings(), CurrentPresetID: p.ID})
	})
	g.PUT("/table", func(c *gin.Context) {
		in := TableSettingsView{Settings: t.Settings()} // fields left out keep their value
		if err := c.ShouldBindJSON(&in); err != nil {
			fail(c, http.StatusBadRequest, "invalid_input", err.Error())
			return
		}
		if err := t.SetSettings(c.Request.Context(), in.Settings, in.CurrentPresetID); err != nil {
			var se *table.SettingsError
			if errors.As(err, &se) {
				c.AbortWithStatusJSON(http.StatusBadRequest, SettingsErrorView{APIError: APIError{Error: err.Error(), Code: "invalid_setting"}, Field: se.Field})
				return
			}
			engineError(c, err)
			return
		}
		saved := t.Settings()
		o.audit(c, "table_settings_changed", "", saved.String())
		if o.Displays != nil {
			o.Displays.Kick() // side names and colors
		}
		p, err := t.CurrentPreset(c.Request.Context())
		if err != nil {
			engineError(c, err)
			return
		}
		c.JSON(http.StatusOK, TableSettingsView{Settings: saved, CurrentPresetID: p.ID})
	})
	if d := o.Displays; d != nil {
		// the texts of the side displays (spec 12 §3.2)
		g.GET("/display-texts", func(c *gin.Context) {
			v, err := d.Texts(c.Request.Context())
			if err != nil {
				engineError(c, err)
				return
			}
			c.JSON(http.StatusOK, v)
		})
		g.GET("/display-look", func(c *gin.Context) {
			l, err := d.Look(c.Request.Context())
			if err != nil {
				engineError(c, err)
				return
			}
			c.JSON(http.StatusOK, l)
		})
		g.PUT("/display-look", func(c *gin.Context) {
			var in displays.Look
			if err := c.ShouldBindJSON(&in); err != nil {
				fail(c, http.StatusBadRequest, "invalid_input", err.Error())
				return
			}
			if err := d.SetLook(c.Request.Context(), in); err != nil {
				if errors.Is(err, displays.ErrInvalidTexts) {
					fail(c, http.StatusBadRequest, "invalid_input", err.Error())
					return
				}
				engineError(c, err)
				return
			}
			o.audit(c, "display_look_changed", "", "")
			c.JSON(http.StatusOK, in)
		})
		// a display's own look (its module card); without one it has the look of all displays
		g.GET("/display-look/:uid/:instance", func(c *gin.Context) {
			l, own, err := d.LookOf(c.Request.Context(), c.Param("uid"), c.Param("instance"))
			if err != nil {
				engineError(c, err)
				return
			}
			c.JSON(http.StatusOK, gin.H{"look": l, "own": own})
		})
		g.PUT("/display-look/:uid/:instance", func(c *gin.Context) {
			var in displays.Look
			if err := c.ShouldBindJSON(&in); err != nil {
				fail(c, http.StatusBadRequest, "invalid_input", err.Error())
				return
			}
			if err := d.SetLookOf(c.Request.Context(), c.Param("uid"), c.Param("instance"), &in); err != nil {
				if errors.Is(err, displays.ErrInvalidTexts) {
					fail(c, http.StatusBadRequest, "invalid_input", err.Error())
					return
				}
				engineError(c, err)
				return
			}
			o.audit(c, "display_look_changed", c.Param("uid")+"/"+c.Param("instance"), "own")
			c.JSON(http.StatusOK, gin.H{"look": in, "own": true})
		})
		g.DELETE("/display-look/:uid/:instance", func(c *gin.Context) {
			if err := d.SetLookOf(c.Request.Context(), c.Param("uid"), c.Param("instance"), nil); err != nil {
				engineError(c, err)
				return
			}
			o.audit(c, "display_look_changed", c.Param("uid")+"/"+c.Param("instance"), "back to all")
			l, _ := d.Look(c.Request.Context())
			c.JSON(http.StatusOK, gin.H{"look": l, "own": false})
		})
		g.PUT("/display-texts", func(c *gin.Context) {
			var in struct {
				Overrides displays.Overrides `json:"overrides"`
			}
			if err := c.ShouldBindJSON(&in); err != nil {
				fail(c, http.StatusBadRequest, "invalid_input", err.Error())
				return
			}
			if err := d.SetTexts(c.Request.Context(), in.Overrides); err != nil {
				if errors.Is(err, displays.ErrInvalidTexts) {
					fail(c, http.StatusBadRequest, "invalid_input", err.Error())
					return
				}
				engineError(c, err)
				return
			}
			o.audit(c, "display_texts_changed", "", "")
			v, err := d.Texts(c.Request.Context())
			if err != nil {
				engineError(c, err)
				return
			}
			c.JSON(http.StatusOK, v)
		})
	}
}

// SettingsErrorView is a 400 for one invalid setting.
type SettingsErrorView struct {
	APIError
	Field string `json:"field"`
}
