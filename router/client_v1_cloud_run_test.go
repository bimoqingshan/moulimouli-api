package router

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestClientV1CloudRunOff(t *testing.T) {
	t.Setenv("CLIENT_V1_WORKSPACE_RUNNER", "")
	engine, owner, _ := setupCloudAgentTestEnv(t)
	list := doClientV1JSON(t, engine, http.MethodGet, "/api/v1/cloud-chats?include_workspaces=1", owner, nil)
	assert.NotContains(t, list.Body.String(), `"workspace_run":true`)
	url := "/api/v1/cloud-workspaces/unavailable/files/example/run"
	assert.Equal(t, http.StatusUnauthorized, doClientV1JSON(t, engine, http.MethodPost, url, "", nil).Code)
	assert.Equal(t, http.StatusServiceUnavailable, doClientV1JSON(t, engine, http.MethodPost, url, owner, nil).Code)
}

func useWorkspaceRunner(t *testing.T) string {
	t.Helper()
	worker := filepath.Join(t.TempDir(), "runner")
	if runtime.GOOS == "windows" {
		worker += ".exe"
	}
	build := exec.Command("go", "build", "-o", worker, "../cmd/client_v1_runner")
	log, err := build.CombinedOutput()
	require.NoError(t, err, string(log))
	t.Setenv("CLIENT_V1_WORKSPACE_RUNNER", worker)
	return worker
}

func TestClientV1CloudRunSavedScript(t *testing.T) {
	worker := useWorkspaceRunner(t)
	engine, owner, other := setupCloudAgentTestEnv(t)
	const spaces = "/api/v1/cloud-workspaces"
	type body = map[string]any
	data := func(method, path string, fields body) body {
		t.Helper()
		rec := doClientV1JSON(t, engine, method, path, owner, fields)
		require.Equal(t, http.StatusOK, rec.Code)
		var response struct{ Data body }
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
		return response.Data
	}
	assert.Equal(t, true, data(http.MethodGet, "/api/v1/cloud-chats?include_workspaces=1", nil)["workspace_run"])
	assert.NotContains(t, data(http.MethodGet, "/api/v1/cloud-chats", nil), "workspace_run")
	files := spaces + "/" + data(http.MethodPost, spaces, body{"name": "Scripts"})["id"].(string) + "/files"
	add := func(path, content string) string {
		t.Helper()
		return data(http.MethodPost, files, body{"path": path, "content": content})["id"].(string)
	}
	url := func(id string) string { return files + "/" + id + "/run" }
	code := func(id string, fields body) int {
		return doClientV1JSON(t, engine, http.MethodPost, url(id), owner, fields).Code
	}
	rev := body{"revision": 1}
	script := add("calc.ts", `const n: number = Number(files["data/数量.txt"]);
        console.log(stdin, n+1, typeof files["private.txt"], Object.isFrozen(files));
        console.info(typeof process, typeof fetch, typeof require);
        console.warn("提醒");`)
	input := add("data/数量.txt", "9")
	add("private.txt", "not shared")
	ref := func(id string) body { return body{"id": id, "revision": 1} }
	with := func(ids ...string) body {
		refs := make([]body, len(ids))
		for i, id := range ids {
			refs[i] = ref(id)
		}
		return body{"revision": 1, "files": refs}
	}
	run := with(input)
	run["stdin"] = "  总计"
	run["source"] = "console.log(99)"
	result := data(http.MethodPost, url(script), run)
	assert.Equal(t, "ok", result["status"])
	assert.Equal(t, script, result["file_id"])
	assert.EqualValues(t, 1, result["revision"])
	assert.GreaterOrEqual(t, result["duration_ms"].(float64), float64(0))
	assert.Equal(t, "  总计 10 undefined true\nundefined undefined undefined\n", result["stdout"])
	assert.Equal(t, "提醒\n", result["stderr"])
	assert.Equal(t, false, result["truncated"])
	saved := add("report.txt", result["stdout"].(string))
	assert.Equal(t, result["stdout"], data(http.MethodGet, files+"/"+saved, nil)["content"])
	assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodPost, url(script), other, run).Code)
	different := spaces + "/" + data(http.MethodPost, spaces, body{"name": "Other"})["id"].(string) + "/files"
	wrong := data(http.MethodPost, different, body{"path": "other.txt", "content": "12"})["id"].(string)
	assert.Equal(t, 404, code(script, with(wrong)))
	assert.Equal(t, 404, code("missing", rev))
	for _, bad := range []body{nil, {}, {"revision": 0}, {"revision": 1, "stdin": "\x00"}, {"revision": 1, "stdin": strings.Repeat("字", 5462)}, with(script), with(input, input), with("a", "b", "c", "d", "e"), with("")} {
		assert.Equal(t, 400, code(script, bad))
	}
	assert.Equal(t, 400, code(input, rev))
	assert.Equal(t, 400, code(add("types.D.TS", ""), rev))
	asset := data(http.MethodPost, "/api/v1/cloud-assets", body{"kind": "file", "name": "ref.txt", "text_content": "not text input"})
	link := data(http.MethodPost, files, body{"path": "ref.js", "asset_id": asset["id"]})["id"].(string)
	assert.Equal(t, 400, code(link, rev))
	assert.Equal(t, 400, code(script, with(link)))
	data(http.MethodPatch, files+"/"+input, body{"revision": 1, "content": "41"})
	assert.Equal(t, 409, code(script, run))
	run["files"] = []body{{"id": input, "revision": 2}}
	assert.Contains(t, data(http.MethodPost, url(script), run)["stdout"], "总计 42")
	data(http.MethodPatch, files+"/"+script, body{"revision": 1, "content": "console.log('changed')"})
	assert.Equal(t, 409, code(script, run))
	run["revision"] = 2
	assert.Equal(t, "changed\n", data(http.MethodPost, url(script), run)["stdout"])

	for _, tc := range []struct{ name, source, status, diagnostic string }{
		{"syntax", "const = ;", "compile_error", "SyntaxError"},
		{"import", `import "other";`, "compile_error", "imports"},
		{"throw", `throw new Error("sample failure");`, "runtime_error", "sample failure"},
		{"rejection", `Promise.reject("rejected");`, "runtime_error", "rejected"},
		{"memory", "const retained = new ArrayBuffer(18 * 1024 * 1024); console.log(retained.byteLength)", "memory_limit", ""},
	} {
		res := data(http.MethodPost, url(add(tc.name+".js", tc.source)), rev)
		assert.Equal(t, tc.status, res["status"], tc.name)
		if tc.diagnostic != "" {
			assert.Contains(t, res["stderr"], tc.diagnostic, tc.name)
		}
	}
	clipped := data(http.MethodPost, url(add("print.JS", `console.error("ab"); console.log("字".repeat(30000));`)), rev)
	assert.Equal(t, true, clipped["truncated"])
	assert.Equal(t, "ab\n", clipped["stderr"])
	assert.Equal(t, ((64<<10)-3)/3, strings.Count(clipped["stdout"].(string), "字"))
	assert.NotContains(t, clipped["stdout"], "�")
	slow := add("loop.js", `console.log("before"); while (true) {}`)
	timedOut := data(http.MethodPost, url(slow), rev)
	assert.Equal(t, "timeout", timedOut["status"])
	assert.Equal(t, "before\n", timedOut["stdout"])

	if runtime.GOOS != "windows" {
		t.Run("cancel frees account", func(t *testing.T) {
			// Synchronize on worker startup, not a fixed delay.
			signal := filepath.Join(t.TempDir(), "start")
			require.NoError(t, os.Symlink(worker, signal+".bin"))
			require.NoError(t, os.WriteFile(signal, []byte("#!/bin/sh\ntest -z \"$TEST_RUN_SENTINEL\" || exit 1\n: > \"$0.ready\"\nexec \"$0.bin\"\n"), 0700))
			t.Setenv("TEST_RUN_SENTINEL", "parent")
			t.Setenv("CLIENT_V1_WORKSPACE_RUNNER", signal)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, url(slow), strings.NewReader(`{"revision":1}`))
			req.Header.Set("Authorization", "Bearer "+owner)
			req.Header.Set("Content-Type", "application/json")
			done := make(chan struct{})
			go func() { defer close(done); engine.ServeHTTP(httptest.NewRecorder(), req) }()
			require.Eventually(t, func() bool { _, err := os.Stat(signal + ".ready"); return err == nil }, 3*time.Second, 10*time.Millisecond)
			assert.Equal(t, 429, doClientV1JSON(t, engine, http.MethodPost, url(script), owner, run).Code)
			cancel()
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("worker did not exit on cancellation")
			}
			assert.Equal(t, 200, doClientV1JSON(t, engine, http.MethodPost, url(script), owner, run).Code)
		})
	}
}

func TestClientV1CloudSchedulesOff(t *testing.T) {
	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "")
	e, owner, _ := setupCloudAgentTestEnv(t)
	page := doClientV1JSON(t, e, http.MethodGet, "/api/v1/cloud-chats?include_workspaces=1", owner, nil)
	require.Equal(t, 200, page.Code)
	assert.NotContains(t, page.Body.String(), `"workspace_schedules":true`)
	url := "/api/v1/cloud-workspaces/missing/schedules"
	assert.Equal(t, 401, doClientV1JSON(t, e, http.MethodPost, url, "", nil).Code)
	assert.Equal(t, 503, doClientV1JSON(t, e, http.MethodPost, url, owner, nil).Code)
}

func TestClientV1CloudSchedules(t *testing.T) {
	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "")
	engine, owner, other := setupCloudAgentTestEnv(t)
	useWorkspaceRunner(t)
	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "true")
	const spaces = "/api/v1/cloud-workspaces"
	const directory = "/api/v1/cloud-chats?include_workspaces=1"
	const counters = "/api/v1/cloud-schedule-reminders"
	type body = map[string]any
	request := func(method, path string, fields body) *httptest.ResponseRecorder {
		return doClientV1JSON(t, engine, method, path, owner, fields)
	}
	data := func(method, path string, fields body) body {
		t.Helper()
		rec := request(method, path, fields)
		require.Equal(t, http.StatusOK, rec.Code)
		var response struct{ Data body }
		require.NoError(t, common.Unmarshal(rec.Body.Bytes(), &response))
		return response.Data
	}
	list := func(path string) []any {
		t.Helper()
		return data(http.MethodGet, path, nil)["items"].([]any)
	}
	page := data(http.MethodGet, directory, nil)
	require.Equal(t, true, page["workspace_schedules"])
	assert.Equal(t, true, page["schedule_enabled"])
	assert.Empty(t, page["schedule_unread"])
	assert.NotContains(t, data(http.MethodGet, "/api/v1/cloud-chats", nil), "schedule_unread")
	id := data(http.MethodPost, spaces, body{"name": "Schedules"})["id"].(string)
	root := spaces + "/" + id
	base := root + "/schedules"
	assert.Empty(t, list(base))
	add := func(path, content string) string {
		t.Helper()
		return data(http.MethodPost, root+"/files", body{"path": path, "content": content})["id"].(string)
	}
	file := add("add.ts", `const n: number=Number(files["data/数量.txt"]); console.log(stdin,n+1,typeof files["hidden.txt"]);console.warn("提醒")`)
	input := add("data/数量.txt", "41")
	add("hidden.txt", "private")
	next := time.Now().Add(time.Hour).UnixMilli()
	create := body{
		"name": "  每日合计  ", "cycle": "daily", "next_at": next,
		"file_id": file, "file_revision": 1, "stdin": "测试",
		"files": []body{{"id": input, "revision": 1, "path": "hidden.txt"}},
	}
	for _, invalid := range []body{
		{"name": " "}, {"name": "a\nb"}, {"name": strings.Repeat("字", 81)}, {"cycle": "minute"}, {"next_at": 1}, {"file_id": input, "files": []body{}}, {"file_revision": 0}, {"files": []body{{"id": file, "revision": 1}}}, {"stdin": strings.Repeat("a", 16385)},
	} {
		fields := maps.Clone(create)
		maps.Copy(fields, invalid)
		assert.Equal(t, 400, request(http.MethodPost, base, fields).Code)
	}
	assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodPost, base, other, create).Code)
	task := data(http.MethodPost, base, create)
	assert.Equal(t, "每日合计", task["name"])
	assert.Equal(t, "add.ts", task["path"])
	assert.Equal(t, "data/数量.txt", task["files"].([]any)[0].(body)["path"])
	assert.Equal(t, "测试", task["stdin"])
	assert.Equal(t, "active", task["state"])
	assert.Equal(t, task, list(base)[0])
	url := base + "/" + task["id"].(string)
	runs := url + "/runs"
	assert.Empty(t, list(runs))
	denied := request(http.MethodDelete, root+"?revision=1&delete_files=true&delete_git=true", nil)
	assert.Equal(t, 409, denied.Code)
	assert.Contains(t, denied.Body.String(), `"code":40905`)
	assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodGet, base, other, nil).Code)
	assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodGet, runs, other, nil).Code)
	paused := data(http.MethodPatch, url, body{"state": "paused", "revision": 1})
	assert.Equal(t, "paused", paused["state"])
	assert.EqualValues(t, 2, paused["revision"])
	assert.Equal(t, 409, request(http.MethodDelete, url+"?revision=1", nil).Code)
	assert.Equal(t, 409, request(http.MethodPatch, url, body{"revision": 1, "state": "active", "next_at": next}).Code)
	assert.Equal(t, 400, request(http.MethodPatch, url, body{"revision": 2, "state": "active", "next_at": 1}).Code)
	dispatch := func(at int64) {
		t.Helper()
		require.NoError(t, service.DispatchClientCloudSchedules(t.Context(), func() time.Time { return time.UnixMilli(at) }))
	}
	dispatch(next)
	assert.Empty(t, list(runs))
	next += 60000
	resumed := data(http.MethodPatch, url, body{"revision": 2, "state": "active", "next_at": next})
	assert.EqualValues(t, next, resumed["next_at"])
	dispatch(next - 10000)
	assert.Empty(t, list(runs))
	dispatch(next)
	dispatch(next)
	history := list(runs)
	require.Len(t, history, 1)
	run := history[0].(body)
	assert.Equal(t, "ok", run["status"])
	assert.Equal(t, "测试 42 undefined\n", run["stdout"])
	assert.Equal(t, "提醒\n", run["stderr"])
	assert.Equal(t, true, run["unread"])
	assert.EqualValues(t, next, run["due_at"])
	assert.EqualValues(t, next+86400000, list(base)[0].(body)["next_at"])
	assert.EqualValues(t, 1, list(base)[0].(body)["unread"])
	assert.EqualValues(t, 1, data(http.MethodGet, directory, nil)["schedule_unread"].(body)[id])
	assert.Equal(t, body{"workspace_schedules": true, "schedule_enabled": true, "schedule_unread": body{id: float64(1)}}, data(http.MethodGet, counters, nil))
	assert.NotContains(t, doClientV1JSON(t, engine, http.MethodGet, counters, other, nil).Body.String(), id)
	assert.Equal(t, 401, doClientV1JSON(t, engine, http.MethodGet, counters, "", nil).Code)
	read := runs + "/" + run["id"].(string) + "/read"
	assert.Equal(t, 404, doClientV1JSON(t, engine, http.MethodPost, read, other, body{}).Code)
	assert.Equal(t, true, data(http.MethodPost, read, body{})["read"])
	assert.Equal(t, true, data(http.MethodPost, read, body{})["read"])
	assert.Empty(t, data(http.MethodGet, directory, nil)["schedule_unread"])
	assert.Empty(t, data(http.MethodGet, counters, nil)["schedule_unread"])
	assert.Equal(t, false, list(runs)[0].(body)["unread"])
	data(http.MethodPatch, root+"/files/"+input, body{"revision": 1, "content": "74"})
	dispatch(next + 86400000)
	history = list(runs)
	require.Len(t, history, 2)
	stale := history[0].(body)
	assert.Equal(t, "stale", stale["status"])
	assert.Empty(t, stale["stdout"])
	latest := list(base)[0].(body)
	assert.Equal(t, "paused", latest["state"])
	activate := body{"revision": latest["revision"], "state": "active", "next_at": next + 172800000}
	assert.Equal(t, 409, request(http.MethodPatch, url, activate).Code)
	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "")
	page = data(http.MethodGet, directory, nil)
	assert.Equal(t, true, page["workspace_schedules"])
	assert.Equal(t, false, page["schedule_enabled"])
	assert.Equal(t, 503, request(http.MethodPatch, url, activate).Code)
	assert.Len(t, list(runs), 2)
	assert.Equal(t, true, data(http.MethodDelete, url+"?revision="+strconv.Itoa(int(latest["revision"].(float64))), nil)["deleted"])
	assert.Empty(t, list(base))
	assert.Equal(t, 404, request(http.MethodGet, runs, nil).Code)
	assert.NotContains(t, data(http.MethodGet, directory, nil), "workspace_schedules")
	assert.Equal(t, body{"workspace_schedules": false, "schedule_enabled": false, "schedule_unread": body{}}, data(http.MethodGet, counters, nil))

	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "true")
	once := body{"name": "One", "file_id": file, "file_revision": 1, "cycle": "once", "next_at": next}
	one := data(http.MethodPost, base, once)
	assert.Equal(t, []any{}, one["files"])
	dispatch(next)
	assert.Equal(t, "completed", list(base)[0].(body)["state"])
	dispatch(next + 86400000)
	assert.Len(t, list(base+"/"+one["id"].(string)+"/runs"), 1)

	// A valid schedule does not authorize execution after the account is disabled.
	disabled := data(http.MethodPost, base, once)
	var account model.User
	require.NoError(t, model.DB.Select("id").Where("username = ?", "agent_user_a").First(&account).Error)
	require.NoError(t, model.DB.Model(&account).Update("status", common.UserStatusDisabled).Error)
	dispatch(next)
	blocked, err := model.ListClientCloudScheduleRuns(account.Id, id, disabled["id"].(string))
	require.NoError(t, err)
	require.Len(t, blocked, 1)
	assert.Equal(t, "unavailable", blocked[0].Status)
	assert.Empty(t, blocked[0].Stdout)
}

func TestClientV1CloudSchedulesInterruptedWhileDisabled(t *testing.T) {
	t.Setenv("CLIENT_V1_WORKSPACE_SCHEDULER", "")
	engine, owner, _ := setupCloudAgentTestEnv(t)
	var user model.User
	require.NoError(t, model.DB.Select("id").Where("username = ?", "agent_user_a").First(&user).Error)
	space, err := model.CreateClientCloudWorkspace(user.Id, "Interrupted", "")
	require.NoError(t, err)
	file, err := model.CreateClientCloudWorkspaceFile(user.Id, space.Id, "one.js", "console.log(1)", "")
	require.NoError(t, err)
	old := time.Now().Add(-2 * time.Minute).UnixMilli()
	task := model.ClientCloudSchedule{WorkspaceId: space.Id, UserId: user.Id, Name: "Previous", FileId: file.Id, Path: file.Path, FileRevision: 1, Inputs: "[]", Cycle: "once", NextAt: old}
	require.NoError(t, model.CreateClientCloudSchedule(&task))
	claimed, err := model.ClaimClientCloudSchedule(old)
	require.NoError(t, err)
	require.NotNil(t, claimed)
	base := "/api/v1/cloud-workspaces/" + space.Id + "/schedules"
	list := doClientV1JSON(t, engine, http.MethodGet, base, owner, nil)
	require.Equal(t, 200, list.Code)
	assert.Contains(t, list.Body.String(), `"state":"paused"`)
	assert.Contains(t, list.Body.String(), `"unread":1`)
	results, err := model.ListClientCloudScheduleRuns(user.Id, space.Id, task.Id)
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, "interrupted", results[0].Status)
	deleted := doClientV1JSON(t, engine, http.MethodDelete, base+"/"+task.Id+"?revision="+strconv.FormatInt(claimed.Revision+1, 10), owner, nil)
	require.Equal(t, 200, deleted.Code)
}
