package server

import (
	"messwerk/internal/bench"
	"messwerk/internal/logic"
	"messwerk/internal/meter"
	"messwerk/internal/scope"
	"messwerk/internal/video"
)

// look sums up the whole bench for the navigation.
func look(meters *meter.Service, scopes *scope.Service, analyzer *logic.Service, cameras *video.Service) func() bench.Glance {
	return func() (g bench.Glance) {
		s := scopes.View()
		g.Scope = bench.Scope{Ready: s.Status.Ready, Running: s.Running}

		l := analyzer.View()
		g.Logic = bench.Logic{
			Ready: l.Status.Ready, Waiting: l.State == logic.Waiting, Taking: l.State == logic.Taking, Captured: l.Capture != nil,
		}

		m := meters.View()
		g.Meter.Ready = m.Status.Ready
		if r := m.Reading; r != nil && m.Status.Ready {
			g.Meter.Text, g.Meter.Unit = r.Text, r.Unit
		}
		if m.Running != nil {
			g.Meter.Since = m.Running.StartedAt
		}

		v := cameras.View("")
		g.Free = v.Free
		g.Video.Devices = len(v.Devices)
		for _, d := range v.Devices {
			if at := d.Since; !at.IsZero() && (g.Video.Since.IsZero() || at.Before(g.Video.Since)) {
				g.Video.Since = at
			}
		}
		return g
	}
}
