package runtime

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
)

const ConversationAssetChunkBytes = 8 << 20
const conversationAssetStagingDir = ".attachment-sync"

func checkConversationAssetSync(root string) error {
	staging := filepath.Join(root, conversationAssetStagingDir)
	if err := conversationAssetPath(root, staging); err != nil {
		return err
	}
	entries, err := os.ReadDir(staging)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("会话附件同步尚未完成")
	}
	return nil
}

// Caller holds the asset lock and has checked the target path. Keep partial
// files outside the attachment tree and publish them only after the last chunk.
func writeConversationAssetChunk(root string, file ConversationFile) error {
	offset := *file.Offset
	size := len(file.Data)
	if file.Rewrite || !strings.HasPrefix(file.Path, "attachments/") ||
		size == 0 || size > ConversationAssetChunkBytes ||
		offset < 0 || offset > domain.WorkbenchAttachmentMaxBytes-int64(size) {
		return fmt.Errorf("invalid conversation attachment chunk")
	}
	staging := filepath.Join(conversationAssetStagingDir, fmt.Sprintf("%x", sha256.Sum256([]byte(file.Path))))
	if err := conversationAssetPath(root, filepath.Join(root, staging)); err != nil {
		return err
	}
	scope, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer scope.Close()
	if err := scope.MkdirAll(conversationAssetStagingDir, 0700); err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_APPEND
	if offset == 0 {
		flags |= os.O_CREATE | os.O_EXCL
	}
	part, err := scope.OpenFile(staging, flags, 0600)
	if err != nil {
		return err
	}
	defer part.Close()
	info, err := part.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != offset {
		return fmt.Errorf("invalid conversation attachment chunk offset")
	}
	if _, err := part.Write(file.Data); err != nil {
		return err
	}
	if !file.Final {
		return nil
	}
	if err := part.Chmod(os.FileMode(file.Mode) & 0777); err != nil {
		return err
	}
	if err := part.Close(); err != nil {
		return err
	}
	return scope.Rename(staging, filepath.FromSlash(file.Path))
}
