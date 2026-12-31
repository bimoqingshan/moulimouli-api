package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Schema before workspace membership was added to cloud conversations.
type conversationBeforeWorkspaces struct {
	Id                 string `gorm:"type:varchar(64);primaryKey"`
	UserId             int    `gorm:"not null;index:idx_cloud_conv_user_updated,priority:1"`
	Title              string `gorm:"type:varchar(255);not null;default:''"`
	Model              string `gorm:"type:varchar(128);not null;default:''"`
	SystemPrompt       string `gorm:"type:text"`
	Pinned             bool   `gorm:"not null;default:false"`
	MessageCount       int    `gorm:"not null;default:0"`
	LastMessagePreview string `gorm:"type:varchar(255);not null;default:''"`
	CreatedAt          int64  `gorm:"bigint;not null"`
	UpdatedAt          int64  `gorm:"bigint;not null;index:idx_cloud_conv_user_updated,priority:2"`
}

func (conversationBeforeWorkspaces) TableName() string {
	return "client_cloud_conversations"
}

func TestClientCloudWorkspaceMigration(t *testing.T) {
	for _, dialect := range []struct{ name, env string }{
		{"sqlite", ""}, {"mysql", "TEST_MYSQL_DSN"}, {"postgres", "TEST_POSTGRES_DSN"},
	} {
		t.Run(dialect.name, func(t *testing.T) {
			dsn := "local"
			if dialect.env != "" {
				dsn = os.Getenv(dialect.env)
				if dsn == "" {
					t.Skip("isolated test database not configured")
				}
			} else {
				oldPath := common.SQLitePath
				common.SQLitePath = filepath.Join(t.TempDir(), "workspace.db")
				t.Cleanup(func() { common.SQLitePath = oldPath })
			}
			t.Setenv("WORKSPACE_TEST_DSN", dsn)
			db, kind, err := chooseDB("WORKSPACE_TEST_DSN", false)
			require.NoError(t, err)
			sqlDB, err := db.DB()
			require.NoError(t, err)
			previousDB, previousKind := DB, common.MainDatabaseType()
			t.Cleanup(func() {
				DB = previousDB
				common.SetMainDatabaseType(previousKind)
				initCol()
				require.NoError(t, sqlDB.Close())
			})
			recorder := &migrationSQLRecorder{}
			DB = db.Session(&gorm.Session{Logger: recorder})
			common.SetMainDatabaseType(kind)
			initCol()
			var version string
			versionSQL := "SELECT version()"
			if dialect.name == "sqlite" {
				versionSQL = "SELECT sqlite_version()"
			}
			require.NoError(t, DB.Raw(versionSQL).Scan(&version).Error)
			t.Logf("Engine %s", version)

			for _, scenario := range []string{"fresh", "upgrade"} {
				t.Run(scenario, func(t *testing.T) {
					testClientCloudWorkspaceSchema(t, scenario, recorder)
				})
			}
		})
	}
}

func testClientCloudWorkspaceSchema(t *testing.T, scenario string, recorder *migrationSQLRecorder) {
	beforeFiles := []any{&ClientCloudWorkspace{}, &ClientCloudConversation{}, &ClientCloudMessage{}, &ClientCloudAsset{}, &ClientCloudMemory{}, &ClientPushToken{}}
	beforeGit := append(beforeFiles, &ClientCloudWorkspaceFile{})
	beforeSchedules := append(beforeGit, &ClientCloudGitCommit{})
	beforeAlerts := append(beforeSchedules, &ClientCloudSchedule{}, &ClientCloudScheduleRun{})
	tables := append(beforeAlerts, &ClientCloudSchedulePush{})
	for _, entity := range tables {
		require.False(t, DB.Migrator().HasTable(entity), "requires an isolated test database with no cloud tables")
	}
	t.Cleanup(func() { require.NoError(t, DB.Migrator().DropTable(tables...)) })

	if scenario == "upgrade" {
		require.NoError(t, DB.AutoMigrate(&conversationBeforeWorkspaces{}, &ClientCloudMessage{}))
		legacy := conversationBeforeWorkspaces{Id: "existing", UserId: 17, Title: "笔记", SystemPrompt: "Keep dates", Pinned: true, MessageCount: 1, CreatedAt: 10, UpdatedAt: 20}
		require.NoError(t, DB.Create(&legacy).Error)
		require.NoError(t, DB.Create(&ClientCloudMessage{Id: "message", UserId: 17, ConversationId: legacy.Id, Role: "user", Content: "Notes", CreatedAt: 20}).Error)
		require.NoError(t, DB.AutoMigrate(beforeFiles...))
	} else {
		require.NoError(t, DB.AutoMigrate(tables...))
		require.NoError(t, CreateClientCloudConversation(&ClientCloudConversation{Id: "existing", UserId: 17, Title: "笔记", SystemPrompt: "Keep dates", Pinned: true, CreatedAt: 10, UpdatedAt: 20}))
	}
	conv, msgs, err := GetClientCloudConversationWithMessages(17, "existing")
	require.NoError(t, err)
	assert.Empty(t, conv.WorkspaceId)
	assert.Equal(t, "笔记", conv.Title)
	assert.Equal(t, "Keep dates", conv.SystemPrompt)
	assert.True(t, conv.Pinned)
	assert.EqualValues(t, 20, conv.UpdatedAt)
	if scenario == "upgrade" {
		require.Len(t, msgs, 1)
		assert.Equal(t, "Notes", msgs[0].Content)
	}

	space, err := CreateClientCloudWorkspace(17, "项目", "Term list")
	require.NoError(t, err)
	attached, err := MoveClientCloudConversation(17, conv.Id, "", space.Id)
	require.NoError(t, err)
	asset := &ClientCloudAsset{UserId: 17, ConversationId: conv.Id, Kind: "image", Name: "banner.png", MimeType: "image/png", SizeBytes: 2048, StoragePath: "images/banner.png"}
	require.NoError(t, CreateClientCloudAsset(asset))
	if scenario == "upgrade" {
		require.NoError(t, DB.AutoMigrate(beforeGit...))
	}

	// Repeat migration with a full-sized UTF-8 file and an existing asset reference.
	content := strings.Repeat("资料", 20000)
	text, err := CreateClientCloudWorkspaceFile(17, space.Id, "notes/Guide.md", content, "")
	require.NoError(t, err)
	link, err := CreateClientCloudWorkspaceFile(17, space.Id, "images/banner.png", "", asset.Id)
	require.NoError(t, err)
	if scenario == "upgrade" {
		require.NoError(t, DB.AutoMigrate(beforeSchedules...))
	}
	first, err := CreateClientCloudGitCommit(17, space.Id, func(commits []ClientCloudGitCommit, files []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		assert.Empty(t, commits)
		require.Len(t, files, 2)
		assert.Equal(t, link.AssetId, files[0].AssetId)
		assert.Equal(t, content, string(files[1].Content))
		return &ClientCloudGitCommit{Oid: strings.Repeat("a", 40), Message: strings.Repeat("稿", 200), CreatedAt: 1234, Changed: 1, Delta: files[1].Content}, nil
	})
	require.NoError(t, err)
	assert.NotEmpty(t, first.Id)
	assert.EqualValues(t, 1, first.Sequence)
	assert.Equal(t, space.Id, first.WorkspaceId)
	assert.Equal(t, 17, first.UserId)
	if scenario == "upgrade" {
		require.NoError(t, DB.AutoMigrate(beforeAlerts...))
	}
	job, run := seedCloudSchedule(t)
	require.False(t, DB.Migrator().HasTable(&User{}), "requires an isolated test database without users")
	require.NoError(t, DB.AutoMigrate(&User{}))
	t.Cleanup(func() { require.NoError(t, DB.Migrator().DropTable(&User{})) })
	for _, id := range []int{60, 61, 62} {
		label := fmt.Sprintf("push-%d", id)
		require.NoError(t, DB.Create(&User{Id: id, Username: label, AffCode: label}).Error)
	}
	legacy, err := UpsertClientPushToken(60, "desktop", "android", "fcm", "desktop-fixture")
	require.NoError(t, err)
	if scenario == "upgrade" {
		require.NoError(t, DB.AutoMigrate(tables...))
	}
	push := &ClientCloudSchedulePush{UserId: 60, Route: "sp_" + strings.Repeat("a", 32), Platform: "android", Language: "zh", Token: strings.Repeat("aB", 256)}
	require.NoError(t, RegisterClientCloudSchedulePush(push))
	recorder.reset()
	require.NoError(t, DB.AutoMigrate(tables...))
	assert.Empty(t, recorder.schemaMutations())
	require.True(t, DB.Migrator().HasIndex(&ClientCloudConversation{}, "idx_cloud_conv_user_updated"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudWorkspace{}, "idx_cloud_workspace_user"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudMessage{}, "idx_cloud_msg_conv_created"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudWorkspaceFile{}, "idx_cloud_file_workspace"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudWorkspaceFile{}, "AssetId"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudAsset{}, "UserId"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudGitCommit{}, "idx_cloud_git_workspace_sequence"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudSchedule{}, "idx_cloud_schedule_due"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudSchedule{}, "idx_cloud_schedule_expiry"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudScheduleRun{}, "idx_cloud_run_claim"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudScheduleRun{}, "idx_cloud_run_unread"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudSchedulePush{}, "idx_cloud_push_route"))
	require.True(t, DB.Migrator().HasIndex(&ClientCloudSchedulePush{}, "idx_cloud_push_token"))
	testCloudSchedulePushOwnership(t, push, legacy)
	testCloudScheduleHistory(t, job, run)
	if scenario == "fresh" {
		testCloudSchedulePushQuota(t)
		testConcurrentCloudPushTransfer(t)
		testCloudScheduleRetention(t, job)
		testCloudScheduleRecovery(t, job)
	}
	testCloudSchedulePushAccountDeletion(t)
	require.Error(t, DB.Create(&ClientCloudConversation{Id: "existing", UserId: 17}).Error)
	spaces, err := ListClientCloudWorkspaces(17)
	require.NoError(t, err)
	assert.Equal(t, []ClientCloudWorkspace{*space}, spaces)
	preserved, messages, err := GetClientCloudConversationWithMessages(17, conv.Id)
	require.NoError(t, err)
	assert.Equal(t, attached, preserved)
	assert.Equal(t, msgs, messages)
	info, err := ClientCloudRunInstructions(17, conv.Id, space.Id)
	require.NoError(t, err)
	assert.Equal(t, "Term list", info)
	_, err = MoveClientCloudConversation(18, conv.Id, "", space.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	files, err := ListClientCloudWorkspaceFiles(17, space.Id)
	require.NoError(t, err)
	require.Len(t, files, 2)
	assert.ElementsMatch(t, []string{text.Id, link.Id}, []string{files[0].Id, files[1].Id})
	for _, file := range files {
		assert.Empty(t, file.Content)
	}
	selected := map[string]int64{text.Id: text.Revision}
	snapshot, err := ClientCloudWorkspaceRunFiles(t.Context(), 17, space.Id, selected)
	require.NoError(t, err)
	require.Len(t, snapshot, 1)
	assert.Equal(t, content, string(snapshot[text.Id].Content))
	_, err = ClientCloudWorkspaceRunFiles(t.Context(), 18, space.Id, selected)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = ClientCloudWorkspaceRunFiles(t.Context(), 17, space.Id, map[string]int64{text.Id: text.Revision, "absent": 1})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	testCloudWorkspaceTextEdits(t, space.Id, text, content)
	_, err = ClientCloudWorkspaceRunFiles(t.Context(), 17, space.Id, selected)
	require.ErrorIs(t, err, ErrCloudWorkspaceConflict)
	testCloudWorkspaceAssetReferences(t, space.Id, link, asset)
	testCloudGitHistory(t, first)
	if scenario == "fresh" {
		testCloudGitWorkspaceLimits(t)
		if !common.UsingMainDatabase(common.DatabaseTypeSQLite) {
			testCloudGitConcurrentCommits(t)
		}
	}

	edited, err := UpdateClientCloudWorkspace(17, space.Id, 1, "新名称", "")
	require.NoError(t, err)
	assert.EqualValues(t, 2, edited.Revision)
	require.ErrorIs(t, DeleteClientCloudWorkspace(18, space.Id, edited.Revision, true, true), gorm.ErrRecordNotFound)
	require.ErrorIs(t, DeleteClientCloudWorkspace(17, space.Id, 1, true, true), ErrCloudWorkspaceConflict)
	require.ErrorIs(t, DeleteClientCloudWorkspace(17, space.Id, edited.Revision, false, true), ErrCloudWorkspaceNotEmpty)
	require.ErrorIs(t, DeleteClientCloudWorkspace(17, space.Id, edited.Revision, true, false), ErrCloudGitHistory)
	history, err := ListClientCloudGitCommits(17, space.Id)
	require.NoError(t, err)
	assert.Len(t, history, 2)
	info, err = ClientCloudRunInstructions(17, conv.Id, space.Id)
	require.NoError(t, err)
	assert.Empty(t, info)
	files, err = ListClientCloudWorkspaceFiles(17, space.Id)
	require.NoError(t, err)
	assert.Len(t, files, 2)
	require.NoError(t, DeleteClientCloudWorkspace(17, space.Id, edited.Revision, true, true))
	var count int64
	require.NoError(t, DB.Model(&ClientCloudWorkspaceFile{}).Where("workspace_id = ?", space.Id).Count(&count).Error)
	assert.Zero(t, count)
	require.NoError(t, DB.Model(&ClientCloudGitCommit{}).Where("workspace_id = ?", space.Id).Count(&count).Error)
	assert.Zero(t, count)
	after, remaining, err := GetClientCloudConversationWithMessages(17, conv.Id)
	require.NoError(t, err)
	assert.Equal(t, conv, after)
	assert.Equal(t, msgs, remaining)
	saved, err := GetClientCloudAssetForUser(17, asset.Id)
	require.NoError(t, err)
	assert.Equal(t, asset, saved)
	refs, err := ReferencedClientCloudAssets(17, []ClientCloudAsset{*saved})
	require.NoError(t, err)
	assert.Empty(t, refs)
	_, err = DeleteClientCloudAssetForUser(17, asset.Id)
	require.NoError(t, err)
	_, err = GetClientCloudAssetForUser(17, asset.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func testCloudWorkspaceTextEdits(t *testing.T, spaceID string, text *ClientCloudWorkspaceFile, content string) {
	current, err := GetClientCloudWorkspaceFile(17, spaceID, text.Id)
	require.NoError(t, err)
	assert.Equal(t, "text", current.Kind)
	assert.Equal(t, "notes/Guide.md", current.Path)
	assert.EqualValues(t, 120000, current.SizeBytes)
	assert.Equal(t, content, string(current.Content))
	require.EqualValues(t, 1, current.Revision)

	_, err = ListClientCloudWorkspaceFiles(18, spaceID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = GetClientCloudWorkspaceFile(18, spaceID, text.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = CreateClientCloudWorkspaceFile(18, spaceID, "other.md", "private", "")
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	empty := ""
	_, err = UpdateClientCloudWorkspaceFile(18, spaceID, text.Id, text.Revision, nil, &empty)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.ErrorIs(t, DeleteClientCloudWorkspaceFile(18, spaceID, text.Id, text.Revision), gorm.ErrRecordNotFound)

	for _, conflict := range []string{"notes/Guide.md", "notes", "notes/Guide.md/child"} {
		_, err = CreateClientCloudWorkspaceFile(17, spaceID, conflict, "", "")
		require.ErrorIs(t, err, ErrCloudFilePathConflict, conflict)
	}
	lower, err := CreateClientCloudWorkspaceFile(17, spaceID, "notes/guide.md", "different file", "")
	require.NoError(t, err)
	assert.NotEqual(t, text.Id, lower.Id)
	_, err = UpdateClientCloudWorkspaceFile(17, spaceID, text.Id, text.Revision, &lower.Path, nil)
	require.ErrorIs(t, err, ErrCloudFilePathConflict)
	renamedPath := "notes/说明.md"
	renamed, err := UpdateClientCloudWorkspaceFile(17, spaceID, text.Id, text.Revision, &renamedPath, nil)
	require.NoError(t, err)
	assert.Equal(t, renamedPath, renamed.Path)
	assert.EqualValues(t, 2, renamed.Revision)
	_, err = UpdateClientCloudWorkspaceFile(17, spaceID, text.Id, text.Revision, nil, &empty)
	require.ErrorIs(t, err, ErrCloudWorkspaceConflict)
	require.ErrorIs(t, DeleteClientCloudWorkspaceFile(17, spaceID, text.Id, text.Revision), ErrCloudWorkspaceConflict)
	preserved, err := GetClientCloudWorkspaceFile(17, spaceID, text.Id)
	require.NoError(t, err)
	assert.Equal(t, renamed.Revision, preserved.Revision)
	assert.Equal(t, content, string(preserved.Content))
	_, err = UpdateClientCloudWorkspaceFile(17, spaceID, text.Id, renamed.Revision, nil, &empty)
	require.NoError(t, err)
	cleared, err := GetClientCloudWorkspaceFile(17, spaceID, text.Id)
	require.NoError(t, err)
	assert.Equal(t, renamedPath, cleared.Path)
	assert.Empty(t, cleared.Content)
	assert.Zero(t, cleared.SizeBytes)
	assert.EqualValues(t, 3, cleared.Revision)
	require.NoError(t, DeleteClientCloudWorkspaceFile(17, spaceID, lower.Id, lower.Revision))
	_, err = GetClientCloudWorkspaceFile(17, spaceID, lower.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
}

func testCloudWorkspaceAssetReferences(t *testing.T, spaceID string, link *ClientCloudWorkspaceFile, asset *ClientCloudAsset) {
	current, err := GetClientCloudWorkspaceFile(17, spaceID, link.Id)
	require.NoError(t, err)
	assert.Equal(t, "asset", current.Kind)
	assert.Equal(t, asset.Id, current.AssetId)
	assert.Equal(t, asset.MimeType, current.MimeType)
	assert.EqualValues(t, asset.SizeBytes, current.SizeBytes)
	replacement := "replace"
	_, err = UpdateClientCloudWorkspaceFile(17, spaceID, link.Id, link.Revision, nil, &replacement)
	require.ErrorIs(t, err, ErrCloudAssetReadOnly)
	other, err := CreateClientCloudWorkspace(18, "Other account", "")
	require.NoError(t, err)
	_, err = CreateClientCloudWorkspaceFile(18, other.Id, "banner.png", "", asset.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = DeleteClientCloudAssetForUser(18, asset.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.NoError(t, DeleteClientCloudWorkspace(18, other.Id, other.Revision, false, false))

	archive, err := CreateClientCloudWorkspace(17, "Archive", "")
	require.NoError(t, err)
	_, err = GetClientCloudWorkspaceFile(17, archive.Id, link.Id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	second, err := CreateClientCloudWorkspaceFile(17, archive.Id, link.Path, "", asset.Id)
	require.NoError(t, err)
	_, err = DeleteClientCloudAssetForUser(17, asset.Id)
	require.ErrorIs(t, err, ErrCloudAssetReferenced)
	require.NoError(t, DeleteClientCloudWorkspaceFile(17, archive.Id, second.Id, second.Revision))
	refs, err := ReferencedClientCloudAssets(17, []ClientCloudAsset{*asset})
	require.NoError(t, err)
	assert.True(t, refs[asset.Id])
	_, err = DeleteClientCloudAssetForUser(17, asset.Id)
	require.ErrorIs(t, err, ErrCloudAssetReferenced)
	require.NoError(t, DeleteClientCloudWorkspace(17, archive.Id, archive.Revision, false, false))
}

func testCloudGitHistory(t *testing.T, first *ClientCloudGitCommit) {
	spaceID := first.WorkspaceId
	_, err := ListClientCloudGitCommits(18, spaceID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, _, err = ReadClientCloudGitState(18, spaceID)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = CreateClientCloudGitCommit(18, spaceID, func([]ClientCloudGitCommit, []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		t.Fatal("a different account cannot inspect or commit the workspace")
		return nil, nil
	})
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)

	commits, files, err := ReadClientCloudGitState(17, spaceID)
	require.NoError(t, err)
	assert.Equal(t, []ClientCloudGitCommit{*first}, commits)
	require.Len(t, files, 2)
	assert.Equal(t, "notes/说明.md", files[1].Path)
	assert.Empty(t, files[1].Content)
	repeated := *first
	repeated.Id = NewClientCloudID("cgit")
	require.Error(t, DB.Create(&repeated).Error)

	_, err = CreateClientCloudGitCommit(17, spaceID, func([]ClientCloudGitCommit, []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		return nil, ErrCloudWorkspaceConflict
	})
	require.ErrorIs(t, err, ErrCloudWorkspaceConflict)
	second, err := CreateClientCloudGitCommit(17, spaceID, func(history []ClientCloudGitCommit, current []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		require.Equal(t, commits, history)
		assert.Equal(t, files, current)
		return &ClientCloudGitCommit{Oid: strings.Repeat("b", 40), Parent: history[0].Oid, Message: "Rename", CreatedAt: 1234, Changed: 2, Delta: "rename"}, nil
	})
	require.NoError(t, err)
	assert.EqualValues(t, 2, second.Sequence)
	assert.NotEqual(t, first.Id, second.Id)
	wire, err := common.Marshal(second)
	require.NoError(t, err)
	var summary map[string]any
	require.NoError(t, common.Unmarshal(wire, &summary))
	assert.Equal(t, map[string]any{"sequence": float64(2), "oid": second.Oid, "parent": first.Oid, "message": "Rename", "created_at": float64(1234), "changed": float64(2)}, summary)

	other, err := CreateClientCloudWorkspace(18, "Other history", "")
	require.NoError(t, err)
	_, err = CreateClientCloudWorkspaceFile(18, other.Id, "demo.txt", "demo", "")
	require.NoError(t, err)
	independent, err := CreateClientCloudGitCommit(18, other.Id, func(history []ClientCloudGitCommit, files []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		assert.Empty(t, history)
		require.Len(t, files, 1)
		return &ClientCloudGitCommit{Oid: first.Oid, Message: "Demo", CreatedAt: 1235, Changed: 1, Delta: files[0].Content}, nil
	})
	require.NoError(t, err)
	assert.EqualValues(t, 1, independent.Sequence)
	require.NoError(t, PurgeClientV1UserMobileData(18))
	for _, entity := range []any{&ClientCloudGitCommit{}, &ClientCloudWorkspaceFile{}, &ClientCloudWorkspace{}} {
		var count int64
		require.NoError(t, DB.Model(entity).Where("user_id = ?", 18).Count(&count).Error)
		assert.Zero(t, count)
	}
	history, err := ListClientCloudGitCommits(17, spaceID)
	require.NoError(t, err)
	assert.Equal(t, []ClientCloudGitCommit{*first, *second}, history)
}

func testCloudGitWorkspaceLimits(t *testing.T) {
	space, err := CreateClientCloudWorkspace(19, "Git limits", "")
	require.NoError(t, err)
	seed, err := CreateClientCloudWorkspaceFile(19, space.Id, "start.txt", "first", "")
	require.NoError(t, err)
	commit, err := CreateClientCloudGitCommit(19, space.Id, func(_ []ClientCloudGitCommit, files []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		return &ClientCloudGitCommit{Oid: strings.Repeat("d", 40), Message: "First", CreatedAt: 1237, Changed: 1, Delta: files[0].Content}, nil
	})
	require.NoError(t, err)
	require.NoError(t, DeleteClientCloudWorkspaceFile(19, space.Id, seed.Id, seed.Revision))

	// Seed the exact supported size across real, individually valid UTF-8 files.
	files := make([]ClientCloudWorkspaceFile, 1000)
	remaining := 16 << 20
	for i := range files {
		name := fmt.Sprintf("file-%04d", i)
		size := min(remaining, 120000)
		files[i] = ClientCloudWorkspaceFile{Id: name, UserId: 19, WorkspaceId: space.Id, Path: name, Kind: "text", Content: LongText(strings.Repeat("x", size)), SizeBytes: int64(size), Revision: 1}
		remaining -= size
	}
	// Avoid retaining the entire fixture in the migration SQL recorder.
	require.NoError(t, DB.Session(&gorm.Session{Logger: logger.Discard}).CreateInBatches(files, 20).Error)
	asset := &ClientCloudAsset{UserId: 19, Kind: "image", Name: "icon.png", MimeType: "image/png", SizeBytes: 5000, StoragePath: "icons/demo.png"}
	require.NoError(t, CreateClientCloudAsset(asset))
	link, err := CreateClientCloudWorkspaceFile(19, space.Id, "icon.png", "", asset.Id)
	require.NoError(t, err)
	_, snapshot, err := ReadClientCloudGitState(19, space.Id)
	require.NoError(t, err)
	assert.Len(t, snapshot, 1001)
	extra, err := CreateClientCloudWorkspaceFile(19, space.Id, "overflow.txt", "", "")
	require.NoError(t, err)
	history, refs, err := ReadClientCloudGitState(19, space.Id)
	require.ErrorIs(t, err, ErrCloudGitTooLarge)
	assert.Equal(t, []ClientCloudGitCommit{*commit}, history)
	assert.Equal(t, []ClientCloudWorkspaceFile{*link}, refs)
	require.NoError(t, DeleteClientCloudWorkspaceFile(19, space.Id, extra.Id, extra.Revision))
	last := files[len(files)-1]
	oneByte := "x"
	_, err = UpdateClientCloudWorkspaceFile(19, space.Id, last.Id, last.Revision, nil, &oneByte)
	require.NoError(t, err)
	history, refs, err = ReadClientCloudGitState(19, space.Id)
	require.ErrorIs(t, err, ErrCloudGitTooLarge)
	assert.Equal(t, []ClientCloudGitCommit{*commit}, history)
	assert.Equal(t, []ClientCloudWorkspaceFile{*link}, refs)
	_, err = CreateClientCloudGitCommit(19, space.Id, func([]ClientCloudGitCommit, []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
		t.Fatal("oversized workspace reached the commit builder")
		return nil, nil
	})
	require.ErrorIs(t, err, ErrCloudGitTooLarge)
	require.NoError(t, DeleteClientCloudWorkspace(19, space.Id, space.Revision, true, true))
}

// Concurrent requests start from the same empty history. On databases with row locks,
// the second builder must see the first commit before checking its expected head.
func testCloudGitConcurrentCommits(t *testing.T) {
	space, err := CreateClientCloudWorkspace(20, "Concurrent changes", "")
	require.NoError(t, err)
	file, err := CreateClientCloudWorkspaceFile(20, space.Id, "initial.txt", "initial", "")
	require.NoError(t, err)
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := CreateClientCloudGitCommit(20, space.Id, func(history []ClientCloudGitCommit, files []ClientCloudWorkspaceFile) (*ClientCloudGitCommit, error) {
				if len(history) != 0 {
					return nil, ErrCloudWorkspaceConflict
				}
				return &ClientCloudGitCommit{Oid: strings.Repeat("c", 40), Message: "Initial", CreatedAt: 1236, Changed: 1, Delta: files[0].Content}, nil
			})
			results <- err
		}()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, ErrCloudWorkspaceConflict)
	require.NoError(t, DeleteClientCloudWorkspaceFile(20, space.Id, file.Id, file.Revision))
	require.ErrorIs(t, DeleteClientCloudWorkspace(20, space.Id, space.Revision, false, false), ErrCloudGitHistory)
	require.NoError(t, DeleteClientCloudWorkspace(20, space.Id, space.Revision, false, true))
}

func seedCloudSchedule(t *testing.T) (*ClientCloudSchedule, *ClientCloudScheduleRun) {
	space, err := CreateClientCloudWorkspace(44, "Scheduled scripts", "")
	require.NoError(t, err)
	file, err := CreateClientCloudWorkspaceFile(44, space.Id, "daily.ts", "console.log(stdin)", "")
	require.NoError(t, err)
	template := &ClientCloudSchedule{UserId: 44, WorkspaceId: space.Id, Name: "Report", FileId: file.Id, FileRevision: file.Revision, Path: file.Path, Stdin: "private input", Inputs: "[]", Cycle: "once", NextAt: 1000}
	require.NoError(t, CreateClientCloudSchedule(template))
	assert.Equal(t, "active", template.State)
	assert.EqualValues(t, 1, template.Revision)
	none, err := ClaimClientCloudSchedule(999)
	require.NoError(t, err)
	require.Nil(t, none)
	task, err := ClaimClientCloudSchedule(1001)
	require.NoError(t, err)
	require.NotNil(t, task)
	assert.Equal(t, "running", task.State)
	assert.EqualValues(t, 2, task.Revision)
	assert.EqualValues(t, 1000, task.NextAt)
	assert.EqualValues(t, 1001, task.StartedAt)
	run := &ClientCloudScheduleRun{Status: "ok", Stdout: LongText(strings.Repeat("x", 65528) + "\x00云"), Stderr: "\x00错", DurationMs: 10, Truncated: true}
	require.NoError(t, CompleteClientCloudSchedule(task, run, 1011))
	require.ErrorIs(t, CompleteClientCloudSchedule(task, &ClientCloudScheduleRun{Status: "late"}, 1012), ErrCloudWorkspaceConflict)
	return template, run
}

func testCloudScheduleHistory(t *testing.T, template *ClientCloudSchedule, run *ClientCloudScheduleRun) {
	space, id := template.WorkspaceId, template.Id
	got, err := GetClientCloudSchedule(44, space, id)
	require.NoError(t, err)
	assert.Equal(t, "completed", got.State)
	assert.EqualValues(t, 1000, got.NextAt)
	assert.EqualValues(t, 3, got.Revision)
	assert.Equal(t, template.Inputs, got.Inputs)
	assert.Equal(t, template.Stdin, got.Stdin)
	wire, err := common.Marshal(got)
	require.NoError(t, err)
	assert.NotContains(t, string(wire), "private input")
	assert.NotContains(t, string(wire), `"inputs"`)
	assert.Contains(t, string(wire), `"cycle":"once"`)
	tasks, err := ListClientCloudSchedules(44, space)
	require.NoError(t, err)
	assert.Equal(t, []ClientCloudSchedule{*got}, tasks)
	exists, err := ClientCloudScheduleHasTasks(44)
	require.NoError(t, err)
	assert.True(t, exists)
	require.ErrorIs(t, DeleteClientCloudWorkspace(44, space, 1, true, true), ErrCloudSchedulesExist)

	runs, err := ListClientCloudScheduleRuns(44, space, id)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.Equal(t, *run, runs[0])
	assert.True(t, runs[0].Unread)
	assert.EqualValues(t, 1000, runs[0].DueAt)
	assert.EqualValues(t, 1001, runs[0].StartedAt)
	assert.Equal(t, space, runs[0].WorkspaceId)
	assert.Equal(t, id, runs[0].ScheduleId)
	duplicate := *run
	duplicate.Id = NewClientCloudID("crun")
	require.Error(t, DB.Create(&duplicate).Error)

	foreign := *template
	foreign.UserId = 45
	require.ErrorIs(t, CreateClientCloudSchedule(&foreign), gorm.ErrRecordNotFound)
	_, err = ListClientCloudSchedules(45, space)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = GetClientCloudSchedule(45, space, id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	_, err = UpdateClientCloudSchedule(45, space, id, got.Revision, "active", 2000)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.ErrorIs(t, DeleteClientCloudSchedule(45, space, id, got.Revision), gorm.ErrRecordNotFound)
	_, err = ListClientCloudScheduleRuns(45, space, id)
	require.ErrorIs(t, err, gorm.ErrRecordNotFound)
	require.ErrorIs(t, ReadClientCloudScheduleRun(45, space, id, run.Id), gorm.ErrRecordNotFound)
	unread, err := ClientCloudScheduleUnread(45)
	require.NoError(t, err)
	assert.Empty(t, unread)
	perTask, err := ClientCloudScheduleUnreadByTask(45, space)
	require.NoError(t, err)
	assert.Empty(t, perTask)
	exists, err = ClientCloudScheduleHasTasks(45)
	require.NoError(t, err)
	assert.False(t, exists)
	unread, err = ClientCloudScheduleUnread(44)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{space: 1}, unread)
	perTask, err = ClientCloudScheduleUnreadByTask(44, space)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{id: 1}, perTask)
	for range 2 {
		require.NoError(t, ReadClientCloudScheduleRun(44, space, id, run.Id))
	}
	perTask, err = ClientCloudScheduleUnreadByTask(44, space)
	require.NoError(t, err)
	assert.Empty(t, perTask)
	runs, err = ListClientCloudScheduleRuns(44, space, id)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	assert.False(t, runs[0].Unread)

	_, err = UpdateClientCloudSchedule(44, space, id, template.Revision, "active", 2000)
	require.ErrorIs(t, err, ErrCloudWorkspaceConflict)
	require.ErrorIs(t, DeleteClientCloudSchedule(44, space, id, template.Revision), ErrCloudWorkspaceConflict)
	require.NoError(t, DeleteClientCloudSchedule(44, space, id, got.Revision))
	require.ErrorIs(t, ReadClientCloudScheduleRun(44, space, id, run.Id), gorm.ErrRecordNotFound)
	exists, err = ClientCloudScheduleHasTasks(44)
	require.NoError(t, err)
	assert.False(t, exists)
}

func testCloudScheduleRetention(t *testing.T, template *ClientCloudSchedule) {
	daily := *template
	daily.Cycle = "daily"
	require.NoError(t, CreateClientCloudSchedule(&daily))
	space := daily.WorkspaceId
	day := (24 * time.Hour).Milliseconds()
	due := daily.NextAt
	var oldest string
	for i := range 21 {
		// Simulate an outage ending exactly on a later tick.
		when := due
		if i == 0 {
			when += 3 * day
		}
		task, err := ClaimClientCloudSchedule(when)
		require.NoError(t, err)
		require.NotNil(t, task)
		assert.Equal(t, due, task.NextAt)
		run := &ClientCloudScheduleRun{Status: "ok", Stdout: LongText(fmt.Sprint(i))}
		require.NoError(t, CompleteClientCloudSchedule(task, run, when))
		if i == 0 {
			oldest = run.Id
		}
		due = when + day
	}
	got, err := GetClientCloudSchedule(44, space, daily.Id)
	require.NoError(t, err)
	assert.Equal(t, "active", got.State)
	assert.Equal(t, due, got.NextAt)
	runs, err := ListClientCloudScheduleRuns(44, space, daily.Id)
	require.NoError(t, err)
	require.Len(t, runs, 20)
	for i, row := range runs {
		assert.Equal(t, fmt.Sprint(20-i), string(row.Stdout))
	}
	require.ErrorIs(t, ReadClientCloudScheduleRun(44, space, daily.Id, oldest), gorm.ErrRecordNotFound)
	unread, err := ClientCloudScheduleUnread(44)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{space: 20}, unread)
	require.NoError(t, DeleteClientCloudSchedule(44, space, daily.Id, got.Revision))
	unread, err = ClientCloudScheduleUnread(44)
	require.NoError(t, err)
	assert.Empty(t, unread)
}

func testCloudScheduleRecovery(t *testing.T, template *ClientCloudSchedule) {
	job := *template
	job.Cycle = "weekly"
	space := job.WorkspaceId
	require.NoError(t, CreateClientCloudSchedule(&job))
	paused, err := UpdateClientCloudSchedule(44, space, job.Id, 1, "paused", job.NextAt)
	require.NoError(t, err)
	assert.Equal(t, "paused", paused.State)
	none, err := ClaimClientCloudSchedule(1000)
	require.NoError(t, err)
	require.Nil(t, none)
	active, err := UpdateClientCloudSchedule(44, space, job.Id, paused.Revision, "active", 2000)
	require.NoError(t, err)
	assert.EqualValues(t, 3, active.Revision)

	type claim struct {
		task *ClientCloudSchedule
		err  error
	}
	start := make(chan struct{})
	out := make(chan claim, 2)
	for range 2 {
		go func() { <-start; task, err := ClaimClientCloudSchedule(2000); out <- claim{task, err} }()
	}
	close(start)
	a, b := <-out, <-out
	require.NoError(t, a.err)
	require.NoError(t, b.err)
	if a.task == nil {
		a, b = b, a
	}
	require.NotNil(t, a.task)
	require.Nil(t, b.task)
	running := a.task
	_, err = UpdateClientCloudSchedule(44, space, job.Id, running.Revision, "paused", 2000)
	require.ErrorIs(t, err, ErrCloudWorkspaceConflict)
	require.ErrorIs(t, DeleteClientCloudSchedule(44, space, job.Id, running.Revision), ErrCloudWorkspaceConflict)
	require.NoError(t, CompleteClientCloudSchedule(running, &ClientCloudScheduleRun{Status: "runtime_error"}, 2100))
	current, err := GetClientCloudSchedule(44, space, job.Id)
	require.NoError(t, err)
	assert.Equal(t, 2000+(168*time.Hour).Milliseconds(), current.NextAt)
	running, err = ClaimClientCloudSchedule(current.NextAt)
	require.NoError(t, err)
	require.NotNil(t, running)
	require.NoError(t, RecoverClientCloudSchedules(running.StartedAt+60000))
	current, err = GetClientCloudSchedule(44, space, job.Id)
	require.NoError(t, err)
	assert.Equal(t, "running", current.State)
	otherSpace, err := CreateClientCloudWorkspace(44, "Separate scripts", "")
	require.NoError(t, err)
	file, err := CreateClientCloudWorkspaceFile(44, otherSpace.Id, "other.js", "console.log(stdin)", "")
	require.NoError(t, err)
	other := &ClientCloudSchedule{UserId: 44, WorkspaceId: otherSpace.Id, Name: "Other job", Cycle: "once", FileId: file.Id, FileRevision: file.Revision, Path: file.Path, Inputs: "[]", NextAt: running.StartedAt}
	require.NoError(t, CreateClientCloudSchedule(other))
	otherClaim, err := ClaimClientCloudSchedule(running.StartedAt)
	require.NoError(t, err)
	require.NotNil(t, otherClaim)
	require.Equal(t, other.Id, otherClaim.Id)
	expired := running.StartedAt + 60001
	require.NoError(t, RecoverClientCloudWorkspaceSchedules(45, space, expired))
	current, err = GetClientCloudSchedule(44, space, job.Id)
	require.NoError(t, err)
	assert.Equal(t, "running", current.State)
	require.NoError(t, RecoverClientCloudWorkspaceSchedules(44, space, expired))
	require.ErrorIs(t, CompleteClientCloudSchedule(running, &ClientCloudScheduleRun{Status: "ok"}, running.StartedAt+60002), ErrCloudWorkspaceConflict)
	untouched, err := GetClientCloudSchedule(44, otherSpace.Id, other.Id)
	require.NoError(t, err)
	assert.Equal(t, "running", untouched.State)
	require.NoError(t, RecoverClientCloudSchedules(expired))
	unreadBySpace, err := ClientCloudScheduleUnread(44)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{space: 2, otherSpace.Id: 1}, unreadBySpace)
	unreadByTask, err := ClientCloudScheduleUnreadByTask(44, space)
	require.NoError(t, err)
	assert.Equal(t, map[string]int64{job.Id: 2}, unreadByTask)
	history, err := ListClientCloudScheduleRuns(44, space, job.Id)
	require.NoError(t, err)
	require.Len(t, history, 2)
	assert.Equal(t, "interrupted", history[0].Status)
	for _, status := range []string{"stale", "unavailable"} {
		current, err = GetClientCloudSchedule(44, space, job.Id)
		require.NoError(t, err)
		assert.Equal(t, "paused", current.State)
		when := current.NextAt + 100000
		_, err = UpdateClientCloudSchedule(44, space, job.Id, current.Revision, "active", when)
		require.NoError(t, err)
		running, err = ClaimClientCloudSchedule(when)
		require.NoError(t, err)
		require.NotNil(t, running)
		require.NoError(t, CompleteClientCloudSchedule(running, &ClientCloudScheduleRun{Status: status}, when))
	}
	current, err = GetClientCloudSchedule(44, space, job.Id)
	require.NoError(t, err)
	assert.Equal(t, "paused", current.State)
	for range 19 {
		other := *template
		require.NoError(t, CreateClientCloudSchedule(&other))
	}
	overflow := *template
	require.ErrorIs(t, CreateClientCloudSchedule(&overflow), ErrCloudScheduleLimit)
	all, err := ListClientCloudSchedules(44, space)
	require.NoError(t, err)
	require.Len(t, all, 20)
	for i := 1; i < len(all); i++ {
		assert.GreaterOrEqual(t, all[i-1].CreatedAt, all[i].CreatedAt)
	}
	inflight, err := ClaimClientCloudSchedule(1000)
	require.NoError(t, err)
	require.NotNil(t, inflight)
	require.NoError(t, PurgeClientV1UserMobileData(44))
	require.ErrorIs(t, CompleteClientCloudSchedule(inflight, &ClientCloudScheduleRun{Status: "ok"}, 2000), ErrCloudWorkspaceConflict)
	exists, err := ClientCloudScheduleHasTasks(44)
	require.NoError(t, err)
	assert.False(t, exists)
	unread, err := ClientCloudScheduleUnread(44)
	require.NoError(t, err)
	assert.Empty(t, unread)
	var count int64
	require.NoError(t, DB.Model(&ClientCloudScheduleRun{}).Where("user_id = ?", 44).Count(&count).Error)
	assert.Zero(t, count)
}

func assertCloudSchedulePushActive(t *testing.T, target *ClientCloudSchedulePush, expected bool) {
	t.Helper()
	active, err := ClientCloudSchedulePushActive(target)
	require.NoError(t, err)
	assert.Equal(t, expected, active)
}

func testCloudSchedulePushOwnership(t *testing.T, initial *ClientCloudSchedulePush, legacy *ClientPushToken) {
	first, err := FindClientCloudSchedulePush(60, initial.Route, "android")
	require.NoError(t, err)
	require.NotNil(t, first)
	assert.Equal(t, initial.Id, first.Id)
	assert.True(t, first.Token == initial.Token)
	wire, err := common.Marshal(first)
	require.NoError(t, err)
	assert.False(t, strings.Contains(string(wire), first.Token))
	assert.False(t, strings.Contains(string(wire), first.TokenDigest))
	assertCloudSchedulePushActive(t, first, true)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", first.UserId).Update("status", common.UserStatusDisabled).Error)
	assertCloudSchedulePushActive(t, first, false)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", first.UserId).Update("status", common.UserStatusEnabled).Error)
	assertCloudSchedulePushActive(t, first, true)

	wrong, err := FindClientCloudSchedulePush(61, first.Route, first.Platform)
	require.NoError(t, err)
	assert.Nil(t, wrong)
	conflict := *first
	conflict.UserId = 61
	assertCloudSchedulePushActive(t, &conflict, false)
	conflict.Token = "different-device"
	require.ErrorIs(t, RegisterClientCloudSchedulePush(&conflict), ErrCloudSchedulePushConflict)
	otherCase := *first
	otherCase.Route = "sp_" + strings.Repeat("b", 32)
	otherCase.Token = strings.ToLower(first.Token)
	require.NoError(t, RegisterClientCloudSchedulePush(&otherCase))
	otherPlatform := *first
	otherPlatform.Platform = "ios"
	require.NoError(t, RegisterClientCloudSchedulePush(&otherPlatform))
	all, err := ListClientCloudSchedulePushes(60)
	require.NoError(t, err)
	require.Len(t, all, 3)

	// A refresh gets a fresh generation even within the same millisecond.
	renewed := *first
	renewed.Language = "en"
	require.NoError(t, RegisterClientCloudSchedulePush(&renewed))
	assert.NotEqual(t, first.Id, renewed.Id)
	assertCloudSchedulePushActive(t, first, false)
	require.NoError(t, RetireClientCloudSchedulePush(first))
	active, err := FindClientCloudSchedulePush(60, first.Route, "android")
	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, renewed.Id, active.Id)
	assert.Equal(t, "en", active.Language)
	rotated := renewed
	rotated.Token = "rotated-token"
	require.NoError(t, RegisterClientCloudSchedulePush(&rotated))
	require.NoError(t, RetireClientCloudSchedulePush(&renewed))
	all, err = ListClientCloudSchedulePushes(60)
	require.NoError(t, err)
	require.Len(t, all, 3)

	// A device can move with the same token. A stale disable or provider
	// response from the old account must not revoke its new registration.
	moved := rotated
	moved.UserId = 61
	moved.Route = "sp_" + strings.Repeat("c", 32)
	require.NoError(t, RegisterClientCloudSchedulePush(&moved))
	assertCloudSchedulePushActive(t, &rotated, false)
	assertCloudSchedulePushActive(t, &moved, true)
	previous, err := FindClientCloudSchedulePush(60, first.Route, "android")
	require.NoError(t, err)
	assert.Nil(t, previous)
	require.NoError(t, DeleteClientCloudSchedulePush(60, moved.Route, "android"))
	require.NoError(t, RetireClientCloudSchedulePush(&rotated))
	current, err := FindClientCloudSchedulePush(61, moved.Route, "android")
	require.NoError(t, err)
	require.NotNil(t, current)
	assert.Equal(t, moved.Id, current.Id)

	// A route conflict must roll back removal of a matching token elsewhere.
	conflict = otherCase
	conflict.Route = moved.Route
	require.ErrorIs(t, RegisterClientCloudSchedulePush(&conflict), ErrCloudSchedulePushConflict)
	stillHere, err := FindClientCloudSchedulePush(60, otherCase.Route, "android")
	require.NoError(t, err)
	require.NotNil(t, stillHere)
	assert.Equal(t, otherCase.Id, stillHere.Id)
	require.NoError(t, PurgeClientV1UserMobileData(61))
	assertCloudSchedulePushActive(t, &moved, false)
	all, err = ListClientCloudSchedulePushes(61)
	require.NoError(t, err)
	assert.Empty(t, len(all))
	for range 2 {
		require.NoError(t, DeleteClientCloudSchedulePush(60, otherCase.Route, "android"))
	}
	assertCloudSchedulePushActive(t, &otherCase, false)
	all, err = ListClientCloudSchedulePushes(60)
	require.NoError(t, err)
	require.Len(t, all, 1)
	assert.Equal(t, otherPlatform.Id, all[0].Id)
	require.NoError(t, RetireClientCloudSchedulePush(&otherPlatform))
	found, err := FindClientPushTarget(60, legacy.DeviceId, legacy.Platform)
	require.NoError(t, err)
	require.NotNil(t, found)
	assert.Equal(t, legacy.Id, found.Id)
}

func testCloudSchedulePushQuota(t *testing.T) {
	var initial ClientCloudSchedulePush
	for i := range 9 {
		row := ClientCloudSchedulePush{UserId: 62, Platform: "android", Language: "zh", Route: fmt.Sprintf("sp_%032x", i), Token: fmt.Sprintf("fixture-%d", i)}
		require.NoError(t, RegisterClientCloudSchedulePush(&row))
		if i == 0 {
			initial = row
		}
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for i := range 2 {
		go func() {
			row := &ClientCloudSchedulePush{UserId: 62, Platform: "android", Language: "en", Route: fmt.Sprintf("sp_%032x", i+9), Token: fmt.Sprintf("extra-%d", i)}
			<-start
			results <- RegisterClientCloudSchedulePush(row)
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	require.NoError(t, a)
	require.ErrorIs(t, b, ErrCloudSchedulePushLimit)
	refreshed := initial
	refreshed.Token = "new-device-value"
	require.NoError(t, RegisterClientCloudSchedulePush(&refreshed))
	refreshed.Route = "sp_" + strings.Repeat("e", 32)
	require.NoError(t, RegisterClientCloudSchedulePush(&refreshed))
	rows, err := ListClientCloudSchedulePushes(62)
	require.NoError(t, err)
	require.Len(t, rows, 10)

	donor := &ClientCloudSchedulePush{UserId: 60, Platform: "android", Language: "zh", Route: "sp_" + strings.Repeat("f", 32), Token: "another-device"}
	require.NoError(t, RegisterClientCloudSchedulePush(donor))
	extra := *donor
	extra.UserId = 62
	extra.Route = "sp_" + strings.Repeat("d", 32)
	require.ErrorIs(t, RegisterClientCloudSchedulePush(&extra), ErrCloudSchedulePushLimit)
	stillHere, err := FindClientCloudSchedulePush(60, donor.Route, "android")
	require.NoError(t, err)
	require.NotNil(t, stillHere)
	assert.Equal(t, donor.Id, stillHere.Id)
	require.NoError(t, RetireClientCloudSchedulePush(donor))
}

func testCloudSchedulePushAccountDeletion(t *testing.T) {
	const userID = 62
	other := &ClientCloudSchedulePush{UserId: 60, Platform: "android", Language: "en", Route: "sp_" + strings.Repeat("3", 32), Token: "other-enrollment"}
	require.NoError(t, RegisterClientCloudSchedulePush(other))
	require.NoError(t, PurgeClientV1UserMobileData(userID))
	// A pending enrollment commits after the initial purge, before soft deletion.
	late := &ClientCloudSchedulePush{UserId: userID, Platform: "android", Language: "zh", Route: "sp_" + strings.Repeat("2", 32), Token: "late-enrollment"}
	require.NoError(t, RegisterClientCloudSchedulePush(late))
	require.NoError(t, PurgeDeletedClientCloudSchedulePushes(userID))
	assertCloudSchedulePushActive(t, late, true)

	require.NoError(t, DB.Delete(&User{Id: userID}).Error)
	assertCloudSchedulePushActive(t, late, false)
	require.NoError(t, PurgeDeletedClientCloudSchedulePushes(userID))
	rows, err := ListClientCloudSchedulePushes(userID)
	require.NoError(t, err)
	assert.Zero(t, len(rows))
	assertCloudSchedulePushActive(t, other, true)
	require.ErrorIs(t, RegisterClientCloudSchedulePush(late), gorm.ErrRecordNotFound)
}

func testConcurrentCloudPushTransfer(t *testing.T) {
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, account := range []int{60, 61} {
		go func() {
			row := &ClientCloudSchedulePush{UserId: account, Platform: "android", Language: "en", Route: fmt.Sprintf("sp_%032x", account), Token: "shared-device"}
			<-start
			results <- RegisterClientCloudSchedulePush(row)
		}()
	}
	close(start)
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	require.NoError(t, a)
	if b != nil {
		require.ErrorIs(t, b, ErrCloudSchedulePushConflict)
	}
	left, err := ListClientCloudSchedulePushes(60)
	require.NoError(t, err)
	right, err := ListClientCloudSchedulePushes(61)
	require.NoError(t, err)
	assert.Equal(t, 1, len(left)+len(right))
}
