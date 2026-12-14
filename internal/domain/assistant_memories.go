package domain

import "time"

const (
	MemoryTextMax      = 500
	MemoryContextLimit = 8
	MemoryLibraryLimit = 64
)

// Empty ProjectID is private. A shared entry is a separately confirmed record.
// Its creator and source cannot be changed by edits or copied from private data.
type AssistantMemory struct {
	ID          string    `json:"id" gorm:"primaryKey;size:32"`
	ProjectID   string    `json:"projectId" gorm:"size:64;not null;index:idx_memory_personal,priority:1;index:idx_memory_project,priority:1"`
	CreatorID   int64     `json:"creatorId" gorm:"not null;index:idx_memory_personal,priority:2"`
	UpdatedBy   int64     `json:"updatedBy" gorm:"not null"`
	Source      string    `json:"source" gorm:"size:16;not null"`
	SessionID   string    `json:"sessionId,omitempty" gorm:"size:64;not null"`
	SourceLabel string    `json:"sourceLabel,omitempty" gorm:"size:128;not null"`
	Kind        string    `json:"kind" gorm:"size:16;not null"`
	Content     string    `json:"content" gorm:"type:text;not null"`
	Confirmed   bool      `json:"confirmed" gorm:"not null;index:idx_memory_personal,priority:3;index:idx_memory_project,priority:2"`
	Revision    int64     `json:"revision" gorm:"not null"`
	CreatedAt   time.Time `json:"createdAt" gorm:"autoCreateTime:false;not null"`
	UpdatedAt   time.Time `json:"updatedAt" gorm:"autoUpdateTime:false;not null;index:idx_memory_personal,priority:4;index:idx_memory_project,priority:3"`
}

type MemoryInput struct {
	ProjectID string `json:"projectId"`
	Kind      string `json:"kind"`
	Content   string `json:"content"`
	Confirmed bool   `json:"confirmed"`
	Revision  int64  `json:"revision"`
}

type MemoryLibrary struct {
	Items        []AssistantMemory `json:"items"`
	CanManage    bool              `json:"canManage"`
	ContextLimit int               `json:"contextLimit"`
}
