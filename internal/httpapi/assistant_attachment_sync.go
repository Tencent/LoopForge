package httpapi

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/runtime"
)

const conversationAssetBatchBytes = 10 << 20

type conversationInputFile struct {
	file runtime.ConversationFile
	size int64
}

func syncConversationInputFiles(root string, capabilities runtime.ConversationProcessResult, send func(runtime.ConversationProcessRequest) error) error {
	files, err := listConversationInputFiles(root)
	if err != nil {
		return err
	}
	// Validate capabilities before clearing the remote asset tree.
	selected := files[:0]
	for _, input := range files {
		path := input.file.Path
		if !capabilities.RoleProfileFiles && runtime.ConversationAgentCLIRoleAsset(path) {
			continue
		}
		if !capabilities.PromptInputFiles && runtime.ConversationPromptInputAsset(path) {
			return fmt.Errorf("执行机器需要升级以支持该执行器的长对话输入")
		}
		if input.size > conversationAssetBatchBytes {
			if !strings.HasPrefix(path, "attachments/") || input.size > domain.WorkbenchAttachmentMaxBytes {
				return fmt.Errorf("会话资产超过大小限制：%s", path)
			}
			if !capabilities.AssetChunks {
				return fmt.Errorf("请升级执行机器以同步超过 10 MiB 的附件：%s", path)
			}
		}
		selected = append(selected, input)
	}
	if err := send(runtime.ConversationProcessRequest{Operation: "resetAssets"}); err != nil {
		return err
	}
	var batch []runtime.ConversationFile
	var batchBytes int64
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		err := send(runtime.ConversationProcessRequest{Operation: "sync", Files: batch})
		batch, batchBytes = nil, 0
		return err
	}
	for _, input := range selected {
		if len(batch) == 32 || batchBytes+input.size > conversationAssetBatchBytes {
			if err := flush(); err != nil {
				return err
			}
		}
		if input.size > conversationAssetBatchBytes {
			if err := sendConversationAttachmentChunks(root, input, send); err != nil {
				return err
			}
			continue
		}
		file, err := readConversationInputFile(root, input)
		if err != nil {
			return err
		}
		batch = append(batch, file)
		batchBytes += input.size
	}
	return flush()
}

func readConversationInputFile(root string, input conversationInputFile) (runtime.ConversationFile, error) {
	file := input.file
	source, err := os.OpenInRoot(root, filepath.FromSlash(file.Path))
	if err != nil {
		return file, err
	}
	defer source.Close()
	file.Data, err = io.ReadAll(io.LimitReader(source, input.size+1))
	if err == nil && int64(len(file.Data)) != input.size {
		err = fmt.Errorf("会话资产在同步期间发生变化：%s", file.Path)
	}
	return file, err
}

func sendConversationAttachmentChunks(root string, input conversationInputFile, send func(runtime.ConversationProcessRequest) error) error {
	source, err := os.OpenInRoot(root, filepath.FromSlash(input.file.Path))
	if err != nil {
		return err
	}
	defer source.Close()
	buf := make([]byte, runtime.ConversationAssetChunkBytes)
	for offset := int64(0); offset < input.size; {
		n := min(int64(len(buf)), input.size-offset)
		if _, err := io.ReadFull(source, buf[:n]); err != nil {
			return err
		}
		chunk := input.file
		at := offset
		chunk.Offset, chunk.Final, chunk.Data = &at, offset+n == input.size, buf[:n]
		if chunk.Final {
			var extra [1]byte
			if n, err := source.Read(extra[:]); n != 0 || err != io.EOF {
				return fmt.Errorf("会话附件在同步期间发生变化：%s", chunk.Path)
			}
		}
		if err := send(runtime.ConversationProcessRequest{Operation: "sync", Files: []runtime.ConversationFile{chunk}}); err != nil {
			return err
		}
		offset += n
	}
	return nil
}
