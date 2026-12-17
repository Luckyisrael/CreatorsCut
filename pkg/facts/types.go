package facts

// Facts is the analysis output contract — everything measurable a worker
// computed about the source footage. The LLM planner reads Facts, never
// pixels. See PLAN.md §5 engine rules.
type Facts struct {
	Meta       Meta       `json:"meta"`
	Transcript Transcript `json:"transcript"`
	Voice      []Interval `json:"voice"`
	Silences   []Interval `json:"silences"`
	Takes      []Take     `json:"takes"`
	Fillers    []Interval `json:"fillers,omitempty"` // um/uh word intervals — planner cuts around these
	Face       FaceTrack  `json:"face"`
	Scenes     []SceneSeg `json:"scenes"`
	// HF measure augmentations (best-effort; absent when the CLI/env is
	// unavailable): frame-accurate shot list, cut strengths, look metrics,
	// and audio onset times for SFX placement.
	Shots     []ShotSeg  `json:"shots,omitempty"`
	Cuts      []CutPoint `json:"cuts,omitempty"`
	Look      *LookStats `json:"look,omitempty"`
	Onsets    []float64  `json:"onsets,omitempty"`
	Audio     AudioFacts `json:"audio"`
	SafeZones *SafeZones `json:"safe_zones,omitempty"`
}

type Meta struct {
	Duration  float64 `json:"duration"`
	FPS       float64 `json:"fps"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	HasAudio  bool    `json:"has_audio"`
	HasMotion bool    `json:"has_motion"` // visual busyness signal for segment classify
}

// Interval is a [Start,End) span in source seconds.
type Interval struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type Transcript struct {
	Language string `json:"language"`
	Text     string `json:"text"`
	Words    []Word `json:"words"`
}

type Word struct {
	Text  string  `json:"text"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Take is a candidate clean reading of a line, for take-selection.
type Take struct {
	ID     string   `json:"id"`
	Start  float64  `json:"start"`
	End    float64  `json:"end"`
	Score  float64  `json:"score"` // fluency/quality heuristic 0..1
	Flags  []string `json:"flags"` // e.g. "retake", "false_start", "noise"
	Reason string   `json:"reason,omitempty"`
}

type FaceTrack struct {
	FPS     float64      `json:"fps"`
	Samples []FaceSample `json:"samples"` // keyframes, not every frame
}

type FaceSample struct {
	T          float64 `json:"t"`
	BBox       BBox    `json:"bbox"` // normalized 0..1
	Confidence float64 `json:"confidence"`
}

type BBox struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// SceneSeg labels a timeline region by visual type — the segment classifier
// output (face-cam vs screen-rec vs motion-gfx vs broll).
type SceneSeg struct {
	Interval
	Type        string  `json:"type"` // face_cam|screen_rec|motion_gfx|broll|mixed
	MotionScore float64 `json:"motion_score"`
}

type AudioFacts struct {
	LUFS        float64   `json:"lufs"`
	MeanVolume  float64   `json:"mean_volume_db"`
	Envelope    []float64 `json:"envelope"` // RMS windows for energy curve
	MusicDetect bool      `json:"music_detect"`
}

// ShotSeg is one camera-shot interval from `hyperframes measure cuts` —
// frame-accurate boundaries including jump cuts/punch-ins. Continues is
// the index of an earlier shot this one resumes (same camera setup).
type ShotSeg struct {
	Interval
	Continues int `json:"continues,omitempty"`
}

// CutPoint is a detected hard cut with its frame-diff strength.
type CutPoint struct {
	T      float64 `json:"t"`
	Change float64 `json:"change"`
}

// LookStats are frame-look metrics from `hyperframes measure look` —
// drives grade selection and "flat/dull footage" detection.
type LookStats struct {
	Luma       float64 `json:"luma"`
	Contrast   float64 `json:"contrast"`
	Saturation float64 `json:"saturation"`
	BwShare    float64 `json:"bw_share"`
	Warmth     float64 `json:"warmth"`
}
