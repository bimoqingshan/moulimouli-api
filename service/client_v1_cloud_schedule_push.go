package service

import (
	"context"
	"errors"
	"regexp"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/i18n"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/bytedance/gopkg/util/gopool"
)

var fcmTokenPattern = regexp.MustCompile(`^[!-~]{1,512}$`)

func ValidSchedulePushToken(platform, token string) bool {
	return platform == "ios" && apnsTokenPattern.MatchString(token) || platform == "android" && fcmTokenPattern.MatchString(token)
}

func (s *ClientV1PushService) SupportsSchedule(platform string) bool {
	return s.Supports(platform, "apns") || s.Supports(platform, "fcm")
}

// A queued alert must never retain task input, output, names or error text.
type scheduleAlert struct {
	workspaceID, scheduleID, runID string
	completed                      bool
}

func (a scheduleAlert) message(target *model.ClientCloudSchedulePush) mobilePush {
	lang := i18n.LangEn
	if target.Language == "zh" {
		lang = i18n.LangZhCN
	}
	kind, key := "schedule_failed", i18n.MsgSchedulePushFailed
	if a.completed {
		kind, key = "schedule_completed", i18n.MsgSchedulePushCompleted
	}
	return mobilePush{
		field: "cloudSchedule", collapse: a.scheduleID, body: i18n.Translate(lang, key),
		data: map[string]string{"route": target.Route, "kind": kind, "workspaceId": a.workspaceID, "scheduleId": a.scheduleID, "runId": a.runID},
	}
}

func (s *ClientV1PushService) deliverSchedule(ctx context.Context, target *model.ClientCloudSchedulePush, alert scheduleAlert) error {
	if !s.SupportsSchedule(target.Platform) {
		return ErrClientV1PushUnavailable
	}
	req, err := s.prepare(ctx, target.Platform, target.Token, alert.message(target))
	if err != nil {
		return err
	}
	// Provider credentials may have required a network refresh. Recheck
	// ownership after it completes, immediately before submitting the alert.
	active, err := model.ClientCloudSchedulePushActive(target)
	if err != nil {
		return ErrClientV1PushUnavailable
	}
	if !active {
		return nil
	}
	err = s.send(req, target.Platform)
	if errors.Is(err, ErrClientV1PushExpired) {
		if retireErr := model.RetireClientCloudSchedulePush(target); retireErr != nil {
			return ErrClientV1PushUnavailable
		}
	}
	return err
}

// Only committed results are eligible. Delivery is best effort and cannot
// delay the scheduler's next claim or change a successful script result.
func notifyCloudSchedule(run *model.ClientCloudScheduleRun) {
	targets, err := model.ListClientCloudSchedulePushes(run.UserId)
	if err != nil {
		logger.LogWarn(context.Background(), common.LogText("cloud schedule notification lookup failed"))
		return
	}
	if len(targets) == 0 {
		return
	}
	alert := scheduleAlert{workspaceID: run.WorkspaceId, scheduleID: run.ScheduleId, runID: run.Id, completed: run.Status == "ok"}
	sender := ClientV1Push()
	for _, target := range targets {
		gopool.Go(func() {
			ctx := context.Background()
			if err := sender.deliverSchedule(ctx, &target, alert); err != nil {
				logger.LogWarn(ctx, common.LogText("cloud schedule notification delivery failed"))
			}
		})
	}
}
