package prodia

// KnownJobType describes one of the curated job types we surface in the CLI's
// interactive picker. The list is non-exhaustive — callers can always pass an
// arbitrary type string via --type.
type KnownJobType struct {
	Type        string `json:"type"`
	Label       string `json:"label"`
	Description string `json:"description"`
	Family      string `json:"family"` // grouping for the picker, e.g. "FLUX", "SDXL"
}

// KnownJobTypes is curated for ergonomics. The Prodia API accepts any valid
// type string; if a new model lands before this list is updated, users can
// still pass --type=foo.bar.baz.v1.
var KnownJobTypes = []KnownJobType{
	{
		Type:        "inference.flux.dev.txt2img.v1",
		Label:       "FLUX.1 [dev] — txt2img",
		Description: "High-quality FLUX dev model. Slower, best fidelity.",
		Family:      "FLUX",
	},
	{
		Type:        "inference.flux.schnell.txt2img.v1",
		Label:       "FLUX.1 [schnell] — txt2img",
		Description: "Distilled FLUX, few-step inference. Fast.",
		Family:      "FLUX",
	},
	{
		Type:        "inference.flux-fast.schnell.txt2img.v2",
		Label:       "FLUX.1 [schnell] fast — txt2img (v2)",
		Description: "Fast-path FLUX schnell, 1–4 steps. Used in the official examples.",
		Family:      "FLUX",
	},
	{
		Type:        "inference.sd1.5.txt2img.v1",
		Label:       "Stable Diffusion 1.5 — txt2img",
		Description: "Classic SD 1.5. Cheap, predictable.",
		Family:      "SD",
	},
	{
		Type:        "inference.sdxl.txt2img.v1",
		Label:       "Stable Diffusion XL — txt2img",
		Description: "SDXL base model. Larger, slower than SD 1.5.",
		Family:      "SDXL",
	},
}

// FindKnown returns the KnownJobType matching the given type string, or nil.
func FindKnown(t string) *KnownJobType {
	for i := range KnownJobTypes {
		if KnownJobTypes[i].Type == t {
			return &KnownJobTypes[i]
		}
	}
	return nil
}
