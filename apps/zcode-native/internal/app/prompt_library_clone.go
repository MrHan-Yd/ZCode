package app

import "zcode-native/internal/contracts"

func clonePromptStringSlice(in []string) []string {
	if in == nil {
		return nil
	}
	return append([]string(nil), in...)
}

func clonePromptFloat(in *float64) *float64 {
	if in == nil {
		return nil
	}
	value := *in
	return &value
}

func clonePromptString(in *string) *string {
	if in == nil {
		return nil
	}
	value := *in
	return &value
}

func clonePromptSummary(in contracts.PromptTemplateSummary) contracts.PromptTemplateSummary {
	in.Tags = clonePromptStringSlice(in.Tags)
	in.Alias = clonePromptString(in.Alias)
	in.LastUsedAt = clonePromptFloat(in.LastUsedAt)
	return in
}

func clonePromptSummaryPointer(in *contracts.PromptTemplateSummary) *contracts.PromptTemplateSummary {
	if in == nil {
		return nil
	}
	value := clonePromptSummary(*in)
	return &value
}

func clonePromptSummaries(in []contracts.PromptTemplateSummary) []contracts.PromptTemplateSummary {
	if in == nil {
		return nil
	}
	out := make([]contracts.PromptTemplateSummary, len(in))
	for index, item := range in {
		out[index] = clonePromptSummary(item)
	}
	return out
}

func clonePromptTemplate(in *contracts.PromptTemplate) *contracts.PromptTemplate {
	if in == nil {
		return nil
	}
	value := *in
	value.Tags = clonePromptStringSlice(in.Tags)
	value.Alias = clonePromptString(in.Alias)
	value.LastUsedAt = clonePromptFloat(in.LastUsedAt)
	return &value
}

func clonePromptWarning(in *contracts.PromptLibraryWarning) *contracts.PromptLibraryWarning {
	if in == nil {
		return nil
	}
	value := *in
	if in.QuarantinePath != nil {
		path := *in.QuarantinePath
		value.QuarantinePath = &path
	}
	if in.Version != nil {
		version := *in.Version
		value.Version = &version
	}
	return &value
}

func clonePromptPlan(in *contracts.ConfigSyncDownloadPlan) *contracts.ConfigSyncDownloadPlan {
	if in == nil {
		return nil
	}
	value := *in
	value.Entries = append([]contracts.PlanEntry(nil), in.Entries...)
	value.RemoteSkipped = append([]contracts.ConfigSyncSkippedRemoteFile(nil), in.RemoteSkipped...)
	if in.Error != nil {
		errorValue := *in.Error
		errorValue.SecretWarnings = append([]contracts.SecretWarning(nil), in.Error.SecretWarnings...)
		value.Error = &errorValue
	}
	return &value
}

func clonePromptBackupList(in *contracts.ConfigSyncBackupList) *contracts.ConfigSyncBackupList {
	if in == nil {
		return nil
	}
	value := *in
	value.Backups = append([]contracts.ConfigSyncBackupInfo(nil), in.Backups...)
	return &value
}
