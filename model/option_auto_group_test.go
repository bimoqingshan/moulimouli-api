package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestValidateOptionValueRejectsInvalidMaxTokenAutoGroups(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "invalid"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, validateOptionValue("MaxTokenAutoGroups", value))
		})
	}
	require.NoError(t, validateOptionValue("MaxTokenAutoGroups", "999999"))
}

func TestValidateOptionValueRejectsSystemTaskRetentionBelowOneDay(t *testing.T) {
	for _, value := range []string{"", "0", "-1", "1.5", "invalid"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, validateOptionValue("system_task_setting.retention_days", value))
		})
	}
	require.NoError(t, validateOptionValue("system_task_setting.retention_days", "1"))
	require.NoError(t, validateOptionValue("system_task_setting.retention_days", "30"))
}

func TestMigrateLegacyMemberGroups(t *testing.T) {
	origType := common.MainDatabaseType()
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	initCol()
	t.Cleanup(func() {
		common.SetMainDatabaseType(origType)
		initCol()
	})

	db, err := gorm.Open(sqlite.Open("file:migrate_legacy_member_groups?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	require.NoError(t, db.AutoMigrate(
		&Option{},
		&User{},
		&Token{},
		&SubscriptionPlan{},
		&UserSubscription{},
		&Ability{},
		&Channel{},
	))

	require.NoError(t, db.Create(&[]Option{
		{Key: "GroupRatio", Value: `{"default":1,"member2":0.95,"member5":0.8,"economy":0.7}`},
		{Key: "group_ratio_setting.group_ratio", Value: `{"default":1,"member3":0.9,"vip":1.5}`},
		{Key: "TopupGroupRatio", Value: `{"default":1,"member4":1,"vip":1.2}`},
		{Key: "UserUsableGroups", Value: `{"default":"Basic member","member2":"Silver","member5":"Diamond","economy":"Economy"}`},
		{Key: "GroupGroupRatio", Value: `{"member5":{"default":0.6},"vip":{"member2":0.5,"default":0.9}}`},
		{Key: "group_ratio_setting.group_group_ratio", Value: `{"member3":{"default":0.8},"economy":{"member4":0.7}}`},
		{Key: "group_ratio_setting.group_special_usable_group", Value: `{"member2":{"+:vip":"VIP"},"default":{"+:member3":"Gold","+:vip":"VIP"},"economy":{"-:member5":""}}`},
		{Key: "AutoGroups", Value: `["member2","default","member5","vip"]`},
		{Key: "ModelRequestRateLimitGroup", Value: `{"member3":[10,1],"vip":[20,1]}`},
	}).Error)

	require.NoError(t, db.Create(&User{Id: 1, Username: "u1", AffCode: "aff1", Group: "member3", Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&User{Id: 2, Username: "u2", AffCode: "aff2", Group: "vip", Status: common.UserStatusEnabled}).Error)

	require.NoError(t, db.Create(&Token{Id: 1, UserId: 1, Key: "tok-1", Group: "member4", AutoGroups: `["member2","vip","member5"]`, Status: common.TokenStatusEnabled}).Error)
	require.NoError(t, db.Create(&Token{Id: 2, UserId: 1, Key: "tok-2", Group: "auto", AutoGroups: `{"groups":["member2","default"],"strategy":"cost","models":{"gpt-4":["member3","vip"],"claude":["member4"]}}`, Status: common.TokenStatusEnabled}).Error)
	require.NoError(t, db.Create(&Token{Id: 3, UserId: 1, Key: "tok-3", Group: "auto", AutoGroups: `["member2"]`, Status: common.TokenStatusEnabled}).Error)

	require.NoError(t, db.Create(&SubscriptionPlan{Id: 1, Title: "p1", UpgradeGroup: "member2", DowngradeGroup: "member5"}).Error)
	require.NoError(t, db.Create(&SubscriptionPlan{Id: 2, Title: "p2", UpgradeGroup: "vip", DowngradeGroup: "default"}).Error)
	require.NoError(t, db.Create(&UserSubscription{Id: 1, UserId: 1, PlanId: 1, UpgradeGroup: "member3", DowngradeGroup: "member4", PrevUserGroup: "member2"}).Error)

	require.NoError(t, db.Create(&Ability{Group: "member2", Model: "gpt-4", ChannelId: 1, Enabled: true}).Error)
	require.NoError(t, db.Create(&Ability{Group: "vip", Model: "gpt-4", ChannelId: 1, Enabled: true}).Error)

	require.NoError(t, db.Create(&Channel{Id: 1, Name: "c1", Group: "member2,vip,member5", Status: common.ChannelStatusEnabled}).Error)
	require.NoError(t, db.Create(&Channel{Id: 2, Name: "c2", Group: "member3", Status: common.ChannelStatusEnabled}).Error)

	// Run twice to prove idempotency.
	require.NoError(t, migrateLegacyMemberGroups(db))
	require.NoError(t, migrateLegacyMemberGroups(db))

	getOpt := func(key string) string {
		var opt Option
		require.NoError(t, db.Where(commonKeyCol+" = ?", key).First(&opt).Error)
		return opt.Value
	}
	assert.JSONEq(t, `{"default":1,"economy":0.7}`, getOpt("GroupRatio"))
	assert.JSONEq(t, `{"default":1,"vip":1.5}`, getOpt("group_ratio_setting.group_ratio"))
	assert.JSONEq(t, `{"default":1,"vip":1.2}`, getOpt("TopupGroupRatio"))
	assert.JSONEq(t, `{"auto":"Smart Routing","default":"Default group","economy":"Economy"}`, getOpt("UserUsableGroups"))
	assert.JSONEq(t, `{"vip":{"default":0.9}}`, getOpt("GroupGroupRatio"))
	assert.JSONEq(t, `{}`, getOpt("group_ratio_setting.group_group_ratio"))
	assert.JSONEq(t, `{"default":{"+:vip":"VIP"}}`, getOpt("group_ratio_setting.group_special_usable_group"))
	assert.JSONEq(t, `["default","vip"]`, getOpt("AutoGroups"))
	assert.JSONEq(t, `{"vip":[20,1]}`, getOpt("ModelRequestRateLimitGroup"))

	var u1, u2 User
	require.NoError(t, db.First(&u1, 1).Error)
	require.NoError(t, db.First(&u2, 2).Error)
	assert.Equal(t, "default", u1.Group)
	assert.Equal(t, "vip", u2.Group)

	var t1, t2, t3 Token
	require.NoError(t, db.First(&t1, 1).Error)
	require.NoError(t, db.First(&t2, 2).Error)
	require.NoError(t, db.First(&t3, 3).Error)
	assert.Equal(t, "default", t1.Group)
	assert.JSONEq(t, `["vip"]`, t1.AutoGroups)
	assert.JSONEq(t, `{"groups":["default"],"strategy":"cost","models":{"gpt-4":["vip"]}}`, t2.AutoGroups)
	assert.Empty(t, t3.AutoGroups)

	var p1, p2 SubscriptionPlan
	require.NoError(t, db.First(&p1, 1).Error)
	require.NoError(t, db.First(&p2, 2).Error)
	assert.Empty(t, p1.UpgradeGroup)
	assert.Empty(t, p1.DowngradeGroup)
	assert.Equal(t, "vip", p2.UpgradeGroup)
	assert.Equal(t, "default", p2.DowngradeGroup)

	var sub UserSubscription
	require.NoError(t, db.First(&sub, 1).Error)
	assert.Empty(t, sub.UpgradeGroup)
	assert.Empty(t, sub.DowngradeGroup)
	assert.Equal(t, "default", sub.PrevUserGroup)

	var abilities []Ability
	require.NoError(t, db.Find(&abilities).Error)
	require.Len(t, abilities, 1)
	assert.Equal(t, "vip", abilities[0].Group)

	var c1, c2 Channel
	require.NoError(t, db.First(&c1, 1).Error)
	require.NoError(t, db.First(&c2, 2).Error)
	assert.Equal(t, "vip", c1.Group)
	assert.Equal(t, "default", c2.Group)
}
