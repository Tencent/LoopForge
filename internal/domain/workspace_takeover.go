package domain

import "time"

// WorkspaceTakeover survives process restarts. Expiration releases the disk
// reservation, not the human decision: a new owner must compare to the original
// baseline or request a new review before the old gate can be used.
type WorkspaceTakeover struct {
	OwnerID   int64     `json:"ownerId"`
	OwnerName string    `json:"ownerName"`
	NodeID    string    `json:"nodeId"`
	Until     time.Time `json:"until"`
}

func (t *WorkspaceTakeover) Protected(now time.Time) bool {
	return t != nil && now.Before(t.Until)
}
