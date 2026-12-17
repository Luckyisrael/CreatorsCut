package ir

import "fmt"

// PlanVersion is the current Edit Plan schema version.
const PlanVersion = 2

// Migrate upgrades a stored plan to the current schema version in place.
// v1 plans (segments only, version 0 or 1) gain a scenes spine built
// from their segments; v2 plans are untouched. Unknown future versions
// are an error — never guess at a newer schema.
func (p *Plan) Migrate() error {
	if p == nil {
		return nil
	}
	switch p.Meta.Version {
	case PlanVersion:
		return nil
	case 0, 1:
		if len(p.Scenes) == 0 {
			for _, seg := range p.Timeline.Segments {
				sp := seg.Speed
				if sp == 0 {
					sp = 1
				}
				p.Scenes = append(p.Scenes, Scene{
					Kind:       SceneFootage,
					Src:        seg.Src,
					In:         seg.In,
					Out:        seg.Out,
					Speed:      sp,
					Layout:     LayoutFull,
					Audio:      AudioVoiceFull,
					Transition: seg.Transition,
					Reason:     seg.Reason,
				})
			}
		}
		p.Meta.Version = PlanVersion
		return nil
	default:
		return fmt.Errorf("plan: unsupported version %d (max %d)", p.Meta.Version, PlanVersion)
	}
}
