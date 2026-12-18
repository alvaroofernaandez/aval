package api

// NotifySettings is the notify.get result and the notify.set params:
// notify.toml as JSON. DND nil means no quiet hours. Path is result only.
type NotifySettings struct {
	Sound NotifySound `json:"sound"`
	DND   *NotifyDND  `json:"dnd"`
	Path  string      `json:"path,omitempty"`
}

// NotifySound is the [sound] table.
type NotifySound struct {
	Enabled bool   `json:"enabled"`
	Blocked string `json:"blocked"`
	Done    string `json:"done"`
}

// NotifyDND is the [dnd] table: the quiet hours as "HH:MM", which may run
// past midnight.
type NotifyDND struct {
	Start string `json:"start"`
	End   string `json:"end"`
}
