package service

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/QuantumNous/new-api/model"
)

// Only regular UTF-8 files from the workspace are represented. No host paths,
// working tree, executable bits, remotes or hooks are involved.
type cloudGitTree struct {
	files map[string][sha1.Size]byte
	dirs  map[string]*cloudGitTree
}

func (tree *cloudGitTree) put(path string, oid [sha1.Size]byte) {
	for {
		name, rest, hasDir := strings.Cut(path, "/")
		if !hasDir {
			if tree.files == nil {
				tree.files = make(map[string][sha1.Size]byte)
			}
			tree.files[name] = oid
			return
		}
		if tree.dirs == nil {
			tree.dirs = make(map[string]*cloudGitTree)
		}
		child := tree.dirs[name]
		if child == nil {
			child = &cloudGitTree{}
			tree.dirs[name] = child
		}
		tree, path = child, rest
	}
}

const (
	cloudGitCommitObject = 1
	cloudGitTreeObject   = 2
	cloudGitBlobObject   = 3
)

type cloudGitObject struct {
	kind     byte
	contents []byte
}

type cloudGitPack struct {
	objects []cloudGitObject
	seen    map[[sha1.Size]byte]bool
}

// Bundle v2 uses Git's SHA-1 object identifiers. Only bundle export retains
// object bodies; a normal commit needs just the names and the storage budget.
func (p *cloudGitPack) add(kind byte, body []byte) [sha1.Size]byte {
	label := [...]string{"", "commit", "tree", "blob"}[kind]
	hash := sha1.New()
	fmt.Fprintf(hash, "%s %d\x00", label, len(body))
	hash.Write(body)
	var id [sha1.Size]byte
	hash.Sum(id[:0])
	if p.seen != nil && !p.seen[id] {
		p.seen[id] = true
		p.objects = append(p.objects, cloudGitObject{kind, body})
	}
	return id
}

func (tree *cloudGitTree) write(pack *cloudGitPack) ([sha1.Size]byte, int) {
	// Git compares directory names as if they end with '/', e.g. docs.txt
	// precedes docs/. The trailing slash is not part of the serialized name.
	names := make([]string, 0, len(tree.files)+len(tree.dirs))
	for name := range tree.files {
		names = append(names, name)
	}
	for name := range tree.dirs {
		names = append(names, name+"/")
	}
	slices.Sort(names)
	var data bytes.Buffer
	cost := 0
	for _, key := range names {
		mode := "100644 "
		name, dir := strings.CutSuffix(key, "/")
		id := tree.files[name]
		if dir {
			mode = "40000 "
			child, childCost := tree.dirs[name].write(pack)
			id = child
			cost += childCost
		}
		data.WriteString(mode)
		data.WriteString(name)
		data.WriteByte(0)
		data.Write(id[:])
	}
	return pack.add(cloudGitTreeObject, data.Bytes()), cost + data.Len() + 64
}

func cloudGitRoot(files map[string][sha1.Size]byte, pack *cloudGitPack) (string, int) {
	var root cloudGitTree
	for path, id := range files {
		root.put(path, id)
	}
	oid, cost := root.write(pack)
	return hex.EncodeToString(oid[:]), cost
}

func (p *cloudGitPack) commit(root string, row *model.ClientCloudGitCommit) string {
	var body bytes.Buffer
	fmt.Fprintf(&body, "tree %s\n", root)
	if row.Parent != "" {
		fmt.Fprintf(&body, "parent %s\n", row.Parent)
	}
	// Use a stable, non-personal author. Do not disclose the account or device.
	identity := fmt.Sprintf("MouliMouli <workspace@users.invalid> %d +0000", row.CreatedAt/1000)
	fmt.Fprintf(&body, "author %s\ncommitter %s\n\n%s\n", identity, identity, row.Message)
	oid := p.add(cloudGitCommitObject, body.Bytes())
	return hex.EncodeToString(oid[:])
}

// Bundle v2 carries a normal PACK with independent zlib streams. The size
// starts with four bits alongside the type, then continues in groups of seven.
func (p *cloudGitPack) bundle(head string) ([]byte, error) {
	var out bytes.Buffer
	fmt.Fprintf(&out, "# v2 git bundle\n%s refs/heads/main\n%s HEAD\n\n", head, head)
	start := out.Len()
	out.WriteString("PACK")
	out.Write(binary.BigEndian.AppendUint32(nil, 2))
	out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(p.objects))))
	z, err := zlib.NewWriterLevel(&out, zlib.BestSpeed)
	if err != nil {
		return nil, err
	}
	for _, object := range p.objects {
		size := len(object.contents)
		b := object.kind<<4 | byte(size&15)
		for size >>= 4; size != 0; size >>= 7 {
			out.WriteByte(b | 0x80)
			b = byte(size & 127)
		}
		out.WriteByte(b)
		z.Reset(&out)
		if _, err := z.Write(object.contents); err != nil {
			return nil, err
		}
		if err := z.Close(); err != nil {
			return nil, err
		}
	}
	sum := sha1.Sum(out.Bytes()[start:])
	out.Write(sum[:])
	if out.Len() > 30<<20 {
		return nil, model.ErrCloudGitTooLarge
	}
	return out.Bytes(), nil
}

func ClientCloudGitBundle(commits []model.ClientCloudGitCommit, head string) ([]byte, error) {
	if len(commits) == 0 || head != commits[len(commits)-1].Oid {
		return nil, model.ErrCloudWorkspaceConflict
	}
	pack := &cloudGitPack{seen: make(map[[sha1.Size]byte]bool)}
	index := make(map[string][sha1.Size]byte)
	parent := ""
	for i := range commits {
		row := &commits[i]
		delta, err := decodeCloudGitDelta(row)
		if err != nil {
			return nil, err
		}
		for path, text := range delta.Files {
			if text == nil {
				delete(index, path)
			} else {
				index[path] = pack.add(cloudGitBlobObject, []byte(*text))
			}
		}
		root, _ := cloudGitRoot(index, pack)
		if row.Parent != parent || pack.commit(root, row) != row.Oid {
			return nil, errors.New("inconsistent workspace Git history")
		}
		parent = row.Oid
	}
	return pack.bundle(head)
}
