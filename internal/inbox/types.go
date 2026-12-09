package inbox

// Image is a saved image: its name in the inbox, and its absolute path, the
// same on the host and in the agents' containers.
type Image struct {
	Name string `json:"name"`
	Path string `json:"path"`
}
