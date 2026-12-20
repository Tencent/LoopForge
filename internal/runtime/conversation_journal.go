package runtime

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
)

// readConversationJournal advances past complete JSONL records. A CLI that
// is still appending the final record will be picked up on the next read.
func readConversationJournal(home *os.Root, path string, offset int64, read func([]byte)) int64 {
	info, err := home.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= offset {
		return offset
	}
	file, err := home.Open(path)
	if err != nil {
		return offset
	}
	defer file.Close()
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return offset
	}
	reader := bufio.NewReader(file)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return offset
		}
		offset += int64(len(line))
		read(line)
	}
}

// The runner publishes normalized child activity alongside native stdout.
// A wrapper keeps it distinct from the provider's own wire format.
func conversationChildActivity(line string) string {
	data, _ := json.Marshal(struct {
		Event string          `json:"event"`
		Frame json.RawMessage `json:"frame"`
	}{"loopforge_subagent_activity", json.RawMessage(line)})
	return string(data)
}
