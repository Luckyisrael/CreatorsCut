package composition

import "fmt"

// iconSVG returns inline SVG markup for a diagram icon. Stroke elements
// carry class "draw" and pathLength=100 so GSAP can animate
// stroke-dashoffset deterministically (seek-safe, no plugin needed).
// Waveform bars use class "wbar" (scaleY stagger). Unknown icons fall
// back to a generic person glyph.
func iconSVG(name string) string {
	const (
		open  = `<svg viewBox="0 0 200 200" style="width:100%;height:auto;display:block" fill="none" stroke="currentColor" stroke-width="6" stroke-linecap="round" stroke-linejoin="round">`
		close = `</svg>`
	)
	draw := func(inner string) string {
		return fmt.Sprintf(`<path class="draw" pathLength="100" d="%s"/>`, inner)
	}
	switch name {
	case "lamp_person":
		return open +
			`<rect class="draw" pathLength="100" x="18" y="58" width="52" height="42" rx="8"/>` +
			draw("M82 68 L118 62") + draw("M84 80 L124 80") + draw("M82 92 L118 98") +
			`<circle class="draw" pathLength="100" cx="156" cy="66" r="17"/>` +
			draw("M126 142 Q156 104 186 142") +
			close
	case "scissors":
		return open +
			`<circle class="draw" pathLength="100" cx="58" cy="138" r="15"/>` +
			`<circle class="draw" pathLength="100" cx="58" cy="62" r="15"/>` +
			draw("M70 128 L142 76") + draw("M70 72 L142 124") +
			close
	case "waveform":
		s := open
		heights := []int{36, 64, 96, 52, 120, 78, 140, 88, 58, 104, 44, 70}
		for i, h := range heights {
			x := 18 + i*15
			s += fmt.Sprintf(`<rect class="wbar" x="%d" y="%d" width="8" height="%d" fill="currentColor"/>`, x, 100-h/2, h)
		}
		return s + close
	case "hourglass":
		return open +
			draw("M52 28 H148") + draw("M52 172 H148") +
			draw("M62 28 L138 172") + draw("M138 28 L62 172") +
			close
	case "chart":
		return open +
			draw("M18 164 L72 118 L112 134 L182 44") +
			`<circle class="draw" pathLength="100" cx="182" cy="44" r="9"/>` +
			close
	case "phone":
		return open +
			`<rect class="draw" pathLength="100" x="64" y="14" width="72" height="172" rx="14"/>` +
			draw("M88 168 H112") +
			close
	case "check":
		return open + draw("M36 104 L84 152 L166 52") + close
	default: // person
		return open +
			`<circle class="draw" pathLength="100" cx="100" cy="58" r="24"/>` +
			draw("M48 168 Q100 104 152 168") +
			close
	}
}
