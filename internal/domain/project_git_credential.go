package domain

import "time"

// ProjectGitCredential lists the public metadata of a project Git credential.
// The token can only be replaced, and is shared through Git's credential helper.
type ProjectGitCredential struct {
	ID        string    `json:"id"`
	Host      string    `json:"host"`
	Username  string    `json:"username,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type ProjectGitCredentialInput struct {
	Host     string `json:"host"`
	Username string `json:"username"`
	Token    string `json:"token"`
}
