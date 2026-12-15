package render

import (
	"fmt"
	"strings"
)

// captionStyle maps a style-pack id to ASS style parameters. The catalog
// grows as styles/ packs land — unknown ids fall back to "clean".
type captionStyle struct {
	Fontname  string
	Fontsize  int
	Primary   string // ASS &HAABBGGRR
	Outline   int
	Alignment int // ASS numpad: 2=bottom-center, 8=top-center, 5=center
	MarginV   int
	Bold      int
}

var captionCatalog = map[string]captionStyle{
	"clean":    {Fontname: "DejaVu Sans", Fontsize: 58, Primary: "&H00FFFFFF", Outline: 3, Alignment: 2, MarginV: 180, Bold: -1},
	"bold":     {Fontname: "DejaVu Sans", Fontsize: 84, Primary: "&H00FFFFFF", Outline: 5, Alignment: 5, MarginV: 0, Bold: -1},
	"terminal": {Fontname: "DejaVu Sans Mono", Fontsize: 54, Primary: "&H0000FF55", Outline: 2, Alignment: 2, MarginV: 200, Bold: -1},
	"neon":     {Fontname: "DejaVu Sans", Fontsize: 64, Primary: "&H00FFFF00", Outline: 4, Alignment: 8, MarginV: 160, Bold: -1},
	"minimal":  {Fontname: "DejaVu Sans", Fontsize: 46, Primary: "&H00FFFFFF", Outline: 1, Alignment: 2, MarginV: 220, Bold: 0},
}

func lookupCaptionStyle(id string) captionStyle {
	if s, ok := captionCatalog[id]; ok {
		return s
	}
	return captionCatalog["clean"]
}

// assHeader emits the script header + Default/hero styles for a caption id.
// PlayRes matches the output frame so margin/alignment values are true pixels.
func assHeader(capStyle string, width, height int) string {
	cs := lookupCaptionStyle(capStyle)
	var b strings.Builder
	fmt.Fprintf(&b, "[Script Info]\nScriptType: v4.00+\nPlayResX: %d\nPlayResY: %d\n\n", width, height)
	b.WriteString("[V4+ Styles]\n")
	b.WriteString("Format: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\n")
	fmt.Fprintf(&b, "Style: Default,%s,%d,%s,&H000000FF,&H00000000,&H80000000,%d,0,0,0,100,100,0,0,1,%d,0,%d,60,60,%d,1\n",
		cs.Fontname, cs.Fontsize, cs.Primary, cs.Bold, cs.Outline, cs.Alignment, cs.MarginV)
	b.WriteString("Style: Hero,DejaVu Sans,72,&H0000FFFF,&H000000FF,&H00000000,&H80000000,-1,0,0,0,100,100,0,0,1,4,0,8,60,60,420,1\n")
	b.WriteString("Style: LowerThird,DejaVu Sans,56,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,-1,0,0,0,100,100,0,0,1,3,0,1,80,60,420,1\n")
	b.WriteString("Style: TitleCard,DejaVu Sans,96,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,-1,0,0,0,100,100,0,0,1,5,0,5,60,60,0,1\n")
	b.WriteString("Style: EndCard,DejaVu Sans,64,&H00FFFFFF,&H000000FF,&H00000000,&H80000000,-1,0,0,0,100,100,0,0,1,4,0,5,60,60,160,1\n\n")
	return b.String()
}
