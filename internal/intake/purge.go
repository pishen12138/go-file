package intake

// PurgeOutcome describes what the storage executor can prove about a purge.
// Only PurgeDurablyRemoved and PurgeAlreadyAbsent prove that no entry remains.
type PurgeOutcome uint8

const (
	PurgeNotRemoved PurgeOutcome = iota
	PurgeDurablyRemoved
	PurgeAlreadyAbsent
	PurgeUnknown
)
