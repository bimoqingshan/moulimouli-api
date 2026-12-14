package common

// BotProtectionOption holds both credential pairs and the active provider in
// one option so a reload cannot publish a new identifier with an old secret.
const BotProtectionOption = "BotProtectionSecret"

type BotProtectionConfig struct {
	Provider   string `json:"provider"`
	SiteKey    string `json:"site_key"`
	SecretKey  string `json:"secret_key"`
	CaptchaID  string `json:"captcha_id"`
	CaptchaKey string `json:"captcha_key"`
}

// BotProtectionLocked requires OptionMapRWMutex. Existing installations use
// the original Turnstile settings until the first provider selection is saved.
func BotProtectionLocked() BotProtectionConfig {
	raw, saved := OptionMap[BotProtectionOption]
	if !saved {
		provider := "none"
		if TurnstileCheckEnabled {
			provider = "turnstile"
		}
		return BotProtectionConfig{Provider: provider, SiteKey: TurnstileSiteKey, SecretKey: TurnstileSecretKey}
	}
	var config BotProtectionConfig
	if UnmarshalJsonStr(raw, &config) != nil {
		return BotProtectionConfig{}
	}
	return config
}

func CurrentBotProtection() BotProtectionConfig {
	OptionMapRWMutex.RLock()
	defer OptionMapRWMutex.RUnlock()
	return BotProtectionLocked()
}
