package service

import (
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

var ErrInvalidCloudGit = errors.New("invalid project path or no Git changes")

type ClientCloudGitChange struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

type ClientCloudGitPreview struct {
	ClientCloudGitChange
	Before *string `json:"before,omitempty"`
	After  *string `json:"after,omitempty"`
}

type ClientCloudGitStatus struct {
	BlockedReason  string                       `json:"blocked_reason,omitempty"`
	BlockedPath    string                       `json:"blocked_path,omitempty"`
	Head           string                       `json:"head"`
	Snapshot       string                       `json:"snapshot"`
	Changes        []ClientCloudGitChange       `json:"changes"`
	ExcludedAssets int                          `json:"excluded_assets"`
	History        []model.ClientCloudGitCommit `json:"history"`
}

type ClientCloudGitRevision struct {
	Commit  model.ClientCloudGitCommit `json:"commit"`
	Changes []ClientCloudGitChange     `json:"changes"`
}

// A nil entry removes a file; a pointer to "" is an empty file. Only the new
// contents of changed paths are persisted, never copies of unchanged blobs.
type cloudGitDelta struct {
	Files     map[string]*string `json:"files"`
	TreeBytes int                `json:"tree_bytes"`
}

func decodeCloudGitDelta(row *model.ClientCloudGitCommit) (cloudGitDelta, error) {
	var delta cloudGitDelta
	err := common.Unmarshal([]byte(row.Delta), &delta)
	return delta, err
}

// JSON already includes each changed file body. Reserve additional space
// for pack framing, the commit message, and all trees (even shared ones).
func (d cloudGitDelta) cost(encodedBytes int) int {
	return encodedBytes + d.TreeBytes + len(d.Files)*64 + 2048
}

func (d cloudGitDelta) apply(files map[string]string) {
	for path, text := range d.Files {
		if text == nil {
			delete(files, path)
		} else {
			files[path] = *text
		}
	}
}

func (d cloudGitDelta) change(base map[string]string, path string) ClientCloudGitChange {
	status := "modified"
	if d.Files[path] == nil {
		status = "deleted"
	} else if _, ok := base[path]; !ok {
		status = "added"
	}
	return ClientCloudGitChange{Path: path, Status: status}
}

func (d cloudGitDelta) changes(base map[string]string) []ClientCloudGitChange {
	changes := make([]ClientCloudGitChange, 0, len(d.Files))
	for path := range d.Files {
		changes = append(changes, d.change(base, path))
	}
	slices.SortFunc(changes, func(a, b ClientCloudGitChange) int { return strings.Compare(a.Path, b.Path) })
	return changes
}

func (d cloudGitDelta) preview(base map[string]string, path string) (*ClientCloudGitPreview, error) {
	after, found := d.Files[path]
	if !found {
		return nil, gorm.ErrRecordNotFound
	}
	item := &ClientCloudGitPreview{ClientCloudGitChange: d.change(base, path), After: after}
	if text, ok := base[path]; ok {
		item.Before = &text
	}
	return item, nil
}

type ClientCloudGitReview struct {
	Status       ClientCloudGitStatus
	root         string
	historyBytes int
	base         map[string]string
	delta        cloudGitDelta
}

func (review *ClientCloudGitReview) Preview(snapshot, path string) (*ClientCloudGitPreview, error) {
	if review.Status.BlockedReason != "" {
		return nil, review.blockingError()
	}
	if snapshot != review.Status.Snapshot {
		return nil, model.ErrCloudWorkspaceConflict
	}
	return review.delta.preview(review.base, path)
}

func validCloudGitPath(path string) bool {
	for part := range strings.SplitSeq(path, "/") {
		name := strings.ToLower(strings.TrimRight(part, ". "))
		if name == ".git" || name == "git~1" || name == ".gitmodules" || strings.Contains(part, ":") {
			return false
		}
	}
	return true
}

func (review *ClientCloudGitReview) blockingError() error {
	if review.Status.BlockedReason == "too_large" {
		return model.ErrCloudGitTooLarge
	}
	return ErrInvalidCloudGit
}

func ReadClientCloudGitReview(userID int, id string) (*ClientCloudGitReview, error) {
	commits, files, err := model.ReadClientCloudGitState(userID, id)
	if errors.Is(err, model.ErrCloudGitTooLarge) {
		// A workspace that grows past the text budget can still export its history.
		status := cloudGitHistoryStatus(commits)
		status.BlockedReason = "too_large"
		status.ExcludedAssets = len(files)
		return &ClientCloudGitReview{Status: status}, nil
	}
	if err != nil {
		return nil, err
	}
	return ReviewClientCloudGit(id, commits, files)
}

func cloudGitHistoryStatus(commits []model.ClientCloudGitCommit) ClientCloudGitStatus {
	status := ClientCloudGitStatus{History: make([]model.ClientCloudGitCommit, len(commits)), Changes: []ClientCloudGitChange{}}
	for i := range commits {
		row := commits[i]
		row.Delta = ""
		status.History[len(commits)-1-i] = row
		status.Head = row.Oid
	}
	return status
}

func ReviewClientCloudGit(workspaceID string, commits []model.ClientCloudGitCommit, files []model.ClientCloudWorkspaceFile) (*ClientCloudGitReview, error) {
	review := &ClientCloudGitReview{Status: cloudGitHistoryStatus(commits), base: make(map[string]string), delta: cloudGitDelta{Files: make(map[string]*string)}}
	status := &review.Status
	for i := range files {
		if files[i].Kind != "text" {
			status.ExcludedAssets++
			continue
		}
		if status.BlockedPath == "" && !validCloudGitPath(files[i].Path) {
			status.BlockedPath = files[i].Path
			status.BlockedReason = "invalid_path"
		}
	}
	if status.BlockedReason != "" {
		return review, nil
	}
	for i := range commits {
		row := &commits[i]
		delta, err := decodeCloudGitDelta(row)
		if err != nil {
			return nil, err
		}
		delta.apply(review.base)
		review.historyBytes += delta.cost(len(row.Delta))
	}
	index := make(map[string][sha1.Size]byte)
	var pack cloudGitPack
	for i := range files {
		file := &files[i]
		if file.Kind != "text" {
			continue
		}
		text := string(file.Content)
		index[file.Path] = pack.add(cloudGitBlobObject, []byte(text))
		if prev, ok := review.base[file.Path]; !ok || prev != text {
			review.delta.Files[file.Path] = &text
		}
	}
	for path := range review.base {
		if _, exists := index[path]; !exists {
			review.delta.Files[path] = nil
		}
	}
	root, treeBytes := cloudGitRoot(index, &pack)
	review.root = root
	review.delta.TreeBytes = treeBytes
	status.Changes = review.delta.changes(review.base)
	// The caller approves both this parent and the exact reviewed text tree.
	sum := sha256.Sum256([]byte(workspaceID + "\x00" + status.Head + "\x00" + root))
	status.Snapshot = hex.EncodeToString(sum[:])
	return review, nil
}

func (review *ClientCloudGitReview) Commit(snapshot, message string) (*model.ClientCloudGitCommit, error) {
	status := review.Status
	if status.BlockedReason != "" {
		return nil, review.blockingError()
	}
	if status.Snapshot != snapshot {
		return nil, model.ErrCloudWorkspaceConflict
	}
	if len(status.Changes) == 0 {
		return nil, ErrInvalidCloudGit
	}
	if len(status.History) >= 1000 {
		return nil, model.ErrCloudGitTooLarge
	}
	row := &model.ClientCloudGitCommit{Parent: status.Head, Message: message, CreatedAt: time.Now().UnixMilli(), Changed: len(status.Changes)}
	encoded, err := common.Marshal(review.delta)
	if err != nil {
		return nil, err
	}
	if review.historyBytes+review.delta.cost(len(encoded)) > 24<<20 {
		return nil, model.ErrCloudGitTooLarge
	}
	row.Delta = model.LongText(encoded)
	var pack cloudGitPack
	row.Oid = pack.commit(review.root, row)
	return row, nil
}

func ClientCloudGitHistorical(commits []model.ClientCloudGitCommit, oid, path string) (any, error) {
	base := make(map[string]string)
	for i := range commits {
		row := &commits[i]
		delta, err := decodeCloudGitDelta(row)
		if err != nil {
			return nil, err
		}
		if row.Oid == oid {
			if path != "" {
				return delta.preview(base, path)
			}
			return ClientCloudGitRevision{Commit: *row, Changes: delta.changes(base)}, nil
		}
		delta.apply(base)
	}
	return nil, gorm.ErrRecordNotFound
}
