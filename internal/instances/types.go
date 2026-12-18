package instances

// The instance manager's shapes, as the UI reads them too (tygo.yaml).

// PreviewAgent is one agent of a deploy preview: what it would run on
// (GET /api/deployments/preview). Names and harnesses only: no folder, no
// endpoint.
type PreviewAgent struct {
	Agent string `json:"agent"`
	// Wanted is the profile it would run on (its override, else the
	// project's), Harness that profile's ("" when it is missing), and Why
	// why it can't run here ("" when it can).
	Wanted  string `json:"wanted"`
	Harness string `json:"harness"`
	Why     string `json:"why"`
	// Continues says whether it would pick up its last conversation here.
	Continues bool `json:"continues"`
}
