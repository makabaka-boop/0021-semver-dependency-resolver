package domain

// LockfileVersion is the current lockfile schema version.
const LockfileVersion = 1

// Lockfile is the serialisable lock artifact exported from a successful
// resolution. It pins every package (direct and transitive) to the exact
// version selected, plus the dependencies each selected version declares so
// the lock file is fully self-describing and reproducible.
type Lockfile struct {
	LockfileVersion int                  `json:"lockfile_version"`
	ResolutionID    int64                `json:"resolution_id"`
	GeneratedAt     string               `json:"generated_at"`
	Resolved        map[string]string    `json:"resolved"`
	Dependencies    map[string][]LockDep `json:"dependencies"`
}

// LockDep is one dependency edge recorded in a lockfile.
type LockDep struct {
	Package    string `json:"package"`
	Constraint string `json:"constraint"`
}
