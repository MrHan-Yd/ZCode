package app

import (
	"strings"

	"zcode-native/internal/contracts"
)

// ---- 深拷贝辅助 ----

func cloneStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneIntPtr(value *int) *int {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneInt64Ptr(value *int64) *int64 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneBoolPtr(value *bool) *bool {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneGithubAuthAccount(account *contracts.GithubAuthAccount) *contracts.GithubAuthAccount {
	if account == nil {
		return nil
	}
	cloned := *account
	cloned.Name = cloneStringPtr(account.Name)
	cloned.AvatarURL = cloneStringPtr(account.AvatarURL)
	return &cloned
}

func cloneModelSmartConfigView(view contracts.ModelSmartConfigView) contracts.ModelSmartConfigView {
	cloned := view
	cloned.Error = cloneStringPtr(view.Error)
	if view.Entries != nil {
		cloned.Entries = make([]contracts.ModelSmartConfigEntry, len(view.Entries))
		for index, entry := range view.Entries {
			cloned.Entries[index] = cloneModelSmartConfigEntry(entry)
		}
	}
	return cloned
}

func cloneModelSmartConfigEntry(entry contracts.ModelSmartConfigEntry) contracts.ModelSmartConfigEntry {
	cloned := entry
	cloned.ModelMatch = cloneStringPtr(entry.ModelMatch)
	cloned.APITypeMatch = cloneStringPtr(entry.APITypeMatch)
	cloned.BaseURLMatch = cloneStringPtr(entry.BaseURLMatch)
	cloned.ProviderID = cloneStringPtr(entry.ProviderID)
	cloned.TemplateID = cloneStringPtr(entry.TemplateID)
	cloned.ModelID = cloneStringPtr(entry.ModelID)
	cloned.Enabled = cloneBoolPtr(entry.Enabled)
	cloned.ContextWindow = cloneIntPtr(entry.ContextWindow)
	cloned.MaxOutputTokens = cloneIntPtr(entry.MaxOutputTokens)
	cloned.ReasoningLevelMap = cloneStringPtr(entry.ReasoningLevelMap)
	cloned.MaxOutputTokensMap = cloneStringPtr(entry.MaxOutputTokensMap)
	if entry.ReasoningLevels != nil {
		cloned.ReasoningLevels = append([]string(nil), entry.ReasoningLevels...)
	}
	cloned.SupportsText = cloneBoolPtr(entry.SupportsText)
	cloned.SupportsImage = cloneBoolPtr(entry.SupportsImage)
	cloned.SupportsVideo = cloneBoolPtr(entry.SupportsVideo)
	cloned.SupportsAudio = cloneBoolPtr(entry.SupportsAudio)
	cloned.SupportsPDF = cloneBoolPtr(entry.SupportsPDF)
	cloned.SupportsToolCall = cloneBoolPtr(entry.SupportsToolCall)
	cloned.SupportsJSONSchemaOutput = cloneBoolPtr(entry.SupportsJSONSchemaOutput)
	cloned.SupportsNativeWebSearch = cloneBoolPtr(entry.SupportsNativeWebSearch)
	cloned.SupportsMidConversationSystem = cloneBoolPtr(entry.SupportsMidConversationSystem)
	return cloned
}

func cloneProviderConfigSyncSnapshot(snapshot ProviderConfigSyncSnapshot) ProviderConfigSyncSnapshot {
	cloned := snapshot
	cloned.Status = cloneConfigSyncStatus(snapshot.Status)
	cloned.ConfigError = cloneConfigSyncError(snapshot.ConfigError)
	cloned.DownloadPlan = cloneConfigSyncPreviewOutcome(snapshot.DownloadPlan)
	if snapshot.SecretWarnings != nil {
		cloned.SecretWarnings = append([]contracts.ConfigSyncSecretWarning(nil), snapshot.SecretWarnings...)
	}
	cloned.Backups = cloneConfigSyncBackupList(snapshot.Backups)
	return cloned
}

func cloneConfigSyncStatus(status contracts.ConfigSyncStatus) contracts.ConfigSyncStatus {
	cloned := status
	cloned.ScopeLabel = cloneStringPtr(status.ScopeLabel)
	cloned.GistIDShort = cloneStringPtr(status.GistIDShort)
	cloned.GistURL = cloneStringPtr(status.GistURL)
	cloned.LastRemoteRevision = cloneIntPtr(status.LastRemoteRevision)
	cloned.LastSyncedAt = cloneInt64Ptr(status.LastSyncedAt)
	if status.SkippedLocalFiles != nil {
		cloned.SkippedLocalFiles = append([]string(nil), status.SkippedLocalFiles...)
	}
	return cloned
}

func cloneConfigSyncError(value *contracts.ConfigSyncError) *contracts.ConfigSyncError {
	if value == nil {
		return nil
	}
	cloned := *value
	if value.SecretWarnings != nil {
		cloned.SecretWarnings = append([]contracts.ConfigSyncSecretWarning(nil), value.SecretWarnings...)
	}
	return &cloned
}

func cloneConfigSyncPreviewOutcome(value *contracts.ConfigSyncPreviewOutcome) *contracts.ConfigSyncPreviewOutcome {
	if value == nil {
		return nil
	}
	cloned := *value
	if value.Entries != nil {
		cloned.Entries = append([]contracts.ConfigSyncPlanEntry(nil), value.Entries...)
	}
	if value.RemoteSkipped != nil {
		cloned.RemoteSkipped = append([]contracts.ConfigSyncSkippedRemoteFile(nil), value.RemoteSkipped...)
	}
	cloned.Error = cloneConfigSyncError(value.Error)
	return &cloned
}

func cloneConfigSyncBackupList(value *contracts.ConfigSyncBackupList) *contracts.ConfigSyncBackupList {
	if value == nil {
		return nil
	}
	cloned := *value
	if value.Backups != nil {
		cloned.Backups = make([]contracts.ConfigSyncBackupInfo, len(value.Backups))
		for index, backup := range value.Backups {
			cloned.Backups[index] = backup
			cloned.Backups[index].ItemCount = cloneIntPtr(backup.ItemCount)
		}
	}
	return &cloned
}

// trimErrorText 保证错误文本不携带前后空白；空串表示无错误。
func trimErrorText(err error) string {
	if err == nil {
		return ""
	}
	return strings.TrimSpace(err.Error())
}
