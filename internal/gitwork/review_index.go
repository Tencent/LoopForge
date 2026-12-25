package gitwork

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const reviewIndexLimit = 32 << 20

// Work on private copies: Git updates shared-index mtimes even on some reads.
// Do not copy arbitrary sharedindex.* files or run Git on the live checkout.
func copyReviewIndex(root *os.Root, metadata checkoutMetadata, snapshot string, hashSize int) (string, error) {
	index, err := readMetadataFile(root, filepath.Join(metadata.dir, "index"), reviewIndexLimit)
	if err != nil {
		return "", err
	}
	if name := sharedIndexName(index, hashSize); name != "" {
		data, err := readMetadataFile(root, filepath.Join(metadata.dir, name), reviewIndexLimit)
		if err != nil {
			return "", err
		}
		if len(data) < hashSize || "sharedindex."+hex.EncodeToString([]byte(data[len(data)-hashSize:])) != name {
			return "", fmt.Errorf("invalid shared index")
		}
		if err := os.WriteFile(filepath.Join(snapshot, name), []byte(data), 0600); err != nil {
			return "", err
		}
	}
	return index, os.WriteFile(filepath.Join(snapshot, "index"), []byte(index), 0600)
}

// A split index's mandatory "link" extension starts with the object-format
// sized digest. Check extension boundaries through the trailing checksum so
// a filename containing "link" isn't treated as a reference. Git validates
// the actual index and its bitmaps when reading the private copy.
func sharedIndexName(index string, size int) string {
	if (size != 20 && size != 32) || len(index) < 12+size || !strings.HasPrefix(index, "DIRC") {
		return ""
	}
	data := index[12 : len(index)-size]
	for {
		pos := strings.Index(data, "link")
		if pos < 0 || len(data)-pos < 8+size {
			return ""
		}
		data = data[pos+4:]
		n := int(binary.BigEndian.Uint32([]byte(data[:4])))
		if n < size || n > len(data)-4 {
			continue
		}
		rest := data[4+n:]
		for len(rest) >= 8 {
			length := int(binary.BigEndian.Uint32([]byte(rest[4:8])))
			if length > len(rest)-8 {
				break
			}
			rest = rest[8+length:]
		}
		if len(rest) == 0 {
			id := data[4 : 4+size]
			if strings.Trim(id, "\x00") == "" {
				return ""
			}
			return "sharedindex." + hex.EncodeToString([]byte(id))
		}
	}
}

// Only the actual Git tree is approvable. Stat cache updates, index format
// changes and intent-to-add records do not change what git commit would write.
func stagedVersion(ctx context.Context, snapshot, head string) (string, error) {
	out, err := reviewCommand(ctx, snapshot, "write-tree").Output()
	tree := strings.TrimSpace(string(out))
	if err != nil || !isObjectID(tree) || len(tree) != len(head) {
		return "", fmt.Errorf("cannot verify staged tree")
	}
	return deliveryState(head, tree), nil
}

func deliveryState(head, tree string) string {
	sum := sha256.Sum256([]byte("staged\x00" + head + "\x00" + tree))
	return hex.EncodeToString(sum[:])
}

// A retry may follow the commit of the approved index. Accept exactly one
// non-merge commit with that parent and tree, and no additional staged edits.
func previousDeliveryState(ctx context.Context, snapshot, head, current string) string {
	raw, err := reviewCommand(ctx, snapshot, "show", "-s", "--format=%P %T", head).Output()
	parts := strings.Fields(string(raw))
	if err != nil || len(parts) != 2 || !isObjectID(parts[0]) || !isObjectID(parts[1]) || deliveryState(head, parts[1]) != current {
		return ""
	}
	parentTree, err := reviewCommand(ctx, snapshot, "rev-parse", "--verify", parts[0]+"^{tree}").Output()
	if err != nil || strings.TrimSpace(string(parentTree)) == parts[1] {
		return ""
	}
	return deliveryState(parts[0], parts[1])
}
