package repo

import "time"

type chatRoomRow struct {
	ID        string     `gorm:"column:id;primaryKey;size:64"`
	ProjectID string     `gorm:"column:project_id;index:idx_chat_rooms_project;size:64"`
	Name      string     `gorm:"column:name;size:128"`
	CreatedBy int64      `gorm:"column:created_by"`
	Payload   []byte     `gorm:"column:payload;type:json"`
	Created   *time.Time `gorm:"column:created_at"`
	Updated   *time.Time `gorm:"column:updated_at"`
}

func (chatRoomRow) TableName() string { return "chat_rooms" }

type chatMessageRow struct {
	ID      string `gorm:"column:id;primaryKey;size:64"`
	RoomID  string `gorm:"column:room_id;index:idx_chat_messages_room;size:64"`
	UserID  int64  `gorm:"column:user_id"`
	Kind    string `gorm:"column:kind;size:32"`
	IssueID string `gorm:"column:issue_id;size:64"`
	// ThreadID is empty for the main timeline.
	ThreadID string     `gorm:"column:thread_id;size:64;index:idx_chat_messages_thread"`
	Payload  []byte     `gorm:"column:payload;type:json"`
	Created  *time.Time `gorm:"column:created_at;index:idx_chat_messages_room,priority:2"`
}

func (chatMessageRow) TableName() string { return "chat_messages" }

type requirementSpaceRow struct {
	ID        string     `gorm:"column:id;primaryKey;size:64"`
	ProjectID string     `gorm:"column:project_id;index:idx_requirement_spaces_project;size:64"`
	IssueID   string     `gorm:"column:issue_id;index:idx_requirement_spaces_issue;size:64"`
	Payload   []byte     `gorm:"column:payload;type:json"`
	Created   *time.Time `gorm:"column:created_at"`
	Updated   *time.Time `gorm:"column:updated_at"`
}

func (requirementSpaceRow) TableName() string { return "requirement_spaces" }

type spaceMemberRow struct {
	SpaceID string     `gorm:"column:space_id;primaryKey;size:64"`
	UserID  int64      `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	Payload []byte     `gorm:"column:payload;type:json"`
	Created *time.Time `gorm:"column:created_at"`
}

func (spaceMemberRow) TableName() string { return "space_members" }

type spaceArtifactRow struct {
	ID      string     `gorm:"column:id;primaryKey;size:64"`
	SpaceID string     `gorm:"column:space_id;index:idx_space_artifacts_space;size:64"`
	Kind    string     `gorm:"column:kind;size:32"`
	Version int        `gorm:"column:version"`
	Payload []byte     `gorm:"column:payload;type:json"`
	Created *time.Time `gorm:"column:created_at"`
	Updated *time.Time `gorm:"column:updated_at"`
}

func (spaceArtifactRow) TableName() string { return "space_artifacts" }

type spaceArtifactRevisionRow struct {
	ArtifactID string     `gorm:"column:artifact_id;primaryKey;size:64"`
	Version    int        `gorm:"column:version;primaryKey;autoIncrement:false"`
	SpaceID    string     `gorm:"column:space_id;size:64"`
	Payload    []byte     `gorm:"column:payload;type:json"`
	Created    *time.Time `gorm:"column:created_at"`
}

func (spaceArtifactRevisionRow) TableName() string { return "space_artifact_revisions" }

type spaceThreadRow struct {
	ID      string     `gorm:"column:id;primaryKey;size:64"`
	SpaceID string     `gorm:"column:space_id;index:idx_space_threads_space;size:64"`
	RunID   string     `gorm:"column:run_id;size:64"`
	Payload []byte     `gorm:"column:payload;type:json"`
	Created *time.Time `gorm:"column:created_at"`
}

func (spaceThreadRow) TableName() string { return "space_threads" }
