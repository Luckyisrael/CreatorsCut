package facts

// SafeZones holds measured clean regions for overlay placement, derived from
// the matte/subject analysis. Coordinates normalized 0..1 of frame.
type SafeZones struct {
	Global      ZoneCoverage `json:"global"`
	PerInterval []ZoneWindow `json:"per_interval"`
}

type ZoneCoverage struct {
	SubjectCoverage float64 `json:"subject_coverage"` // fraction of frame covered by subject
	ClearerSide     string  `json:"clearer_side"`     // "left"|"right"|"top"|"bottom"
}

type ZoneWindow struct {
	Start   float64      `json:"start"`
	End     float64      `json:"end"`
	Zones   ZoneCoverage `json:"zones"`
	Regions []Rect       `json:"regions"` // largest clear rects, normalized
}

type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}
