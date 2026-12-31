package router

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientV1CloudWorkspaceGit(t *testing.T) {
	engine, owner, other := setupCloudAgentTestEnv(t)
	const spaces = "/api/v1/cloud-workspaces"
	request := func(method, path string, body map[string]any) *httptest.ResponseRecorder {
		return doClientV1JSON(t, engine, method, path, owner, body)
	}
	data := func(method, path string, body map[string]any) map[string]any {
		t.Helper()
		rec := request(method, path, body)
		require.Equal(t, http.StatusOK, rec.Code)
		var response struct{ Data map[string]any }
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
		return response.Data
	}
	space := spaces + "/" + data(http.MethodPost, spaces, map[string]any{"name": "Local"})["id"].(string)
	git := space + "/git"
	files := space + "/files"
	status := func() map[string]any { return data(http.MethodGet, git, nil) }
	first := status()
	assert.Empty(t, first["head"])
	assert.Empty(t, first["history"])
	assert.Empty(t, first["changes"])
	assert.Equal(t, true, data(http.MethodGet, "/api/v1/cloud-chats?include_workspaces=1", nil)["workspace_git"])
	assert.NotContains(t, data(http.MethodGet, "/api/v1/cloud-chats", nil), "workspace_git")
	assert.Equal(t, http.StatusNotFound, doClientV1JSON(t, engine, http.MethodGet, git, other, nil).Code)
	assert.Equal(t, http.StatusUnauthorized, doClientV1JSON(t, engine, http.MethodGet, git, "", nil).Code)
	commit := func(snapshot any, message string) map[string]any {
		return map[string]any{"message": message, "snapshot": snapshot}
	}
	assert.Equal(t, 400, request(http.MethodPost, git+"/commits", commit(first["snapshot"], "empty")).Code)
	add := func(path, text string) string {
		return data(http.MethodPost, files, map[string]any{"path": path, "content": text})["id"].(string)
	}
	const path = "docs/笔记 +#?.md"
	const initial = "  hello 💬\r\n"
	fileID := add(path, initial)
	large := strings.Repeat("字", 40000)
	add("docs.txt", large)
	empty := add("empty.txt", "")
	asset := data(http.MethodPost, "/api/v1/cloud-assets", map[string]any{"kind": "file", "name": "ref.txt", "text_content": "outside git"})
	data(http.MethodPost, files, map[string]any{"path": "ref.txt", "asset_id": asset["id"]})
	before := status()
	assert.Len(t, before["changes"], 3)
	assert.EqualValues(t, 1, before["excluded_assets"])
	assert.NotContains(t, before, "content")
	lookup := git + "/change?path=" + url.QueryEscape(path)
	assert.Equal(t, 409, request(http.MethodGet, lookup+"&snapshot="+first["snapshot"].(string), nil).Code)
	preview := data(http.MethodGet, lookup+"&snapshot="+before["snapshot"].(string), nil)
	assert.Equal(t, initial, preview["after"])
	assert.NotContains(t, preview, "before")
	for _, bad := range []string{"  ", "one\ntwo", strings.Repeat("字", 201)} {
		assert.Equal(t, 400, request(http.MethodPost, git+"/commits", commit(before["snapshot"], bad)).Code)
	}
	create := commit(before["snapshot"], " 初始版本 ")
	assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodPost, git+"/commits", other, create).Code)
	main := data(http.MethodPost, git+"/commits", create)
	head := main["oid"].(string)
	require.Len(t, head, 40)
	assert.Equal(t, "初始版本", main["message"])
	assert.Empty(t, main["parent"])
	assert.NotContains(t, main, "delta")
	assert.Equal(t, 409, request(http.MethodPost, git+"/commits", create).Code)
	clean := status()
	assert.Empty(t, clean["changes"])
	assert.Equal(t, head, clean["head"])
	change := map[string]any{"revision": 1, "content": "new\n"}
	data(http.MethodPatch, files+"/"+fileID, change)
	edited := status()
	assert.Len(t, edited["changes"], 1)
	data(http.MethodDelete, files+"/"+empty+"?revision=1", nil)
	assert.Equal(t, 409, request(http.MethodPost, git+"/commits", commit(edited["snapshot"], "missed delete")).Code)
	second := data(http.MethodPost, git+"/commits", commit(status()["snapshot"], "Revised"))
	oid := second["oid"].(string)
	assert.Equal(t, head, second["parent"])
	assert.EqualValues(t, 2, second["sequence"])
	history := status()["history"].([]any)
	require.Len(t, history, 2)
	assert.Equal(t, oid, history[0].(map[string]any)["oid"])
	detail := data(http.MethodGet, git+"/commits/"+oid, nil)
	assert.Len(t, detail["changes"], 2)
	previous := data(http.MethodGet, lookup+"&oid="+oid, nil)
	assert.Equal(t, initial, previous["before"])
	assert.Equal(t, "new\n", previous["after"])
	deleted := data(http.MethodGet, git+"/change?path=empty.txt&oid="+oid, nil)
	assert.Equal(t, "", deleted["before"])
	assert.NotContains(t, deleted, "after")
	add("copy.md", previous["before"].(string))
	// A working file named like Git metadata must not strand prior commits.
	ready := status()
	for _, reserved := range []string{".Git/config", "docs/.gitmodules", "git~1/index", "notes:a.md"} {
		held := add(reserved, "private")
		blocked := status()
		assert.Equal(t, "invalid_path", blocked["blocked_reason"])
		assert.Equal(t, reserved, blocked["blocked_path"])
		assert.Equal(t, oid, blocked["head"])
		assert.Empty(t, blocked["snapshot"])
		assert.Empty(t, blocked["changes"])
		assert.Len(t, blocked["history"], 2)
		assert.EqualValues(t, 1, blocked["excluded_assets"])
		assert.Equal(t, 400, request(http.MethodPost, git+"/commits", commit(ready["snapshot"], "blocked")).Code)
		assert.Equal(t, 200, request(http.MethodGet, git+"/bundle?head="+oid, nil).Code)
		data(http.MethodDelete, files+"/"+held+"?revision=1", nil)
	}
	assert.Equal(t, ready["snapshot"], status()["snapshot"])
	assert.Equal(t, 400, request(http.MethodGet, lookup+"&oid="+oid+"&snapshot="+ready["snapshot"].(string), nil).Code)
	assert.Equal(t, 404, request(http.MethodGet, git+"/commits/"+strings.Repeat("0", 40), nil).Code)
	assert.Equal(t, 404, request(http.MethodGet, git+"/change?path=missing&oid="+oid, nil).Code)
	assert.Equal(t, 400, request(http.MethodGet, git+"/bundle?head=main", nil).Code)
	assert.Equal(t, 409, request(http.MethodGet, git+"/bundle?head="+head, nil).Code)
	for _, p := range []string{git + "/bundle?head=" + oid, lookup + "&oid=" + oid, git + "/commits/" + head} {
		assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodGet, p, other, nil).Code)
	}
	bundle := request(http.MethodGet, git+"/bundle?head="+oid, nil)
	require.Equal(t, http.StatusOK, bundle.Code)
	assert.Equal(t, "application/x-git-bundle", bundle.Header().Get("Content-Type"))
	assert.True(t, strings.HasPrefix(bundle.Body.String(), "# v2 git bundle\n"))
	t.Run("clone", func(t *testing.T) {
		binary, err := exec.LookPath("git")
		if err != nil {
			t.Skip("git CLI unavailable for interoperability check")
		}
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, "workspace.bundle"), bundle.Body.Bytes(), 0600))
		run := func(args ...string) string {
			t.Helper()
			cmd := exec.Command(binary, args...)
			cmd.Dir = root
			cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + root, "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file"}
			out, err := cmd.CombinedOutput()
			require.NoError(t, err, string(out))
			return string(out)
		}
		run("clone", "--quiet", "workspace.bundle", "project")
		run("-C", "project", "fsck", "--strict")
		assert.Equal(t, "main\n", run("-C", "project", "branch", "--show-current"))
		assert.Equal(t, oid+"\n"+head+"\n", run("-C", "project", "log", "--format=%H"))
		assert.Equal(t, "Revised\n初始版本\n", run("-C", "project", "log", "--format=%s"))
		assert.Equal(t, initial, run("-C", "project", "show", "HEAD~:"+path))
		assert.Equal(t, large, run("-C", "project", "show", "HEAD:docs.txt"))
		assert.Equal(t, "new\n", run("-C", "project", "show", "HEAD:"+path))
		assert.Equal(t, "", run("-C", "project", "show", "HEAD~:empty.txt"))
		assert.NoFileExists(t, filepath.Join(root, "project", "empty.txt"))
		assert.NoFileExists(t, filepath.Join(root, "project", "ref.txt"))
		assert.NoFileExists(t, filepath.Join(root, "project", "copy.md"))
	})
	// Cross the workspace limit without issuing a thousand HTTP requests.
	var saved model.ClientCloudWorkspaceFile
	require.NoError(t, model.DB.First(&saved, "id = ?", fileID).Error)
	bulk := make([]model.ClientCloudWorkspaceFile, 998)
	for i := range bulk {
		name := "bulk-" + strconv.Itoa(i)
		bulk[i] = model.ClientCloudWorkspaceFile{Id: name, WorkspaceId: saved.WorkspaceId, UserId: saved.UserId, Path: name, Kind: "text", Revision: 1}
	}
	require.NoError(t, model.DB.CreateInBatches(bulk, 50).Error)
	oversized := status()
	assert.Equal(t, "too_large", oversized["blocked_reason"])
	assert.Empty(t, oversized["snapshot"])
	assert.EqualValues(t, 1, oversized["excluded_assets"])
	assert.Equal(t, oid, oversized["head"])
	assert.Len(t, oversized["history"], 2)
	assert.Equal(t, http.StatusRequestEntityTooLarge, request(http.MethodPost, git+"/commits", commit(ready["snapshot"], "too large")).Code)
	assert.Equal(t, 200, request(http.MethodGet, git+"/bundle?head="+oid, nil).Code)
	require.Equal(t, 409, request(http.MethodDelete, space+"?revision=1&delete_files=true", nil).Code)
	assert.Equal(t, oid, status()["head"])
	require.Equal(t, 200, request(http.MethodDelete, space+"?revision=1&delete_files=true&delete_git=true", nil).Code)
	assert.Equal(t, 404, request(http.MethodGet, git, nil).Code)
}
