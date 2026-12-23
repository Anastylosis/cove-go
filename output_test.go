package cove

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func readKeys(t reflect.Type, out map[string]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous && f.Tag.Get("json") == "" {
			readKeys(f.Type, out)
			continue
		}
		if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != "" && name != "-" {
			out[name] = true
		}
	}
}

// What the Go types read is what Cove's document says it sends: a misspelt
// tag is unknown to Cove, and a property nobody reads is listed here.
func TestOutputTypesMatchTheSpec(t *testing.T) {
	schemas := specDoc["components"].(map[string]any)["schemas"].(map[string]any)
	contextTags := []string{"contextTagApplications"} // TagApplications
	tagKeys := []string{}                             // Tag reads three schemas: what one lacks another has
	for _, k := range []string{"TagDto", "TagDetailDto", "TagListDto"} {
		for p := range schemas[k].(map[string]any)["properties"].(map[string]any) {
			tagKeys = append(tagKeys, p)
		}
	}
	// Where a type reads several schemas, extra names what only others have.
	for _, c := range []struct {
		schema string
		typ    any
		unread []string
		extra  []string
	}{
		{"VideoDto", Video{}, contextTags, nil},
		{"VideoFileDto", VideoFile{}, nil, nil},
		{"FieldProvenanceDto", FieldProvenance{}, nil, nil},
		{"CaptionDto", Caption{}, nil, nil},
		{"FingerprintDto", Fingerprint{}, nil, nil},
		{"GroupSummaryDto", GroupRef{}, nil, nil},
		{"GallerySummaryDto", GalleryRef{}, nil, nil},
		{"PerformerSummaryDto", PerformerRef{}, []string{"gender", "birthdate", "deathDate", "country", "favorite", "imagePath", "videoCount", "imageCount", "galleryCount", "audioCount", "textCount"}, nil},
		{"VrDescriptorDto", VideoVR{}, nil, nil},
		{"TagDto", Tag{}, []string{"provenance", "effectiveDurationSec", "effectiveDurationPercent", "canReportIncorrect", "tagGroupSortOrder"}, tagKeys},
		{"TagDetailDto", Tag{}, nil, tagKeys},
		{"TagListDto", Tag{}, []string{"tagGroupSortOrder"}, tagKeys},
		{"PerformerDto", Performer{}, nil, nil},
		{"StudioDto", Studio{}, nil, nil},
		{"ImageDto", Image{}, contextTags, nil},
		{"ImageFileDto", ImageFile{}, nil, nil},
		{"GalleryDto", Gallery{}, nil, nil},
		{"GalleryFileInfoDto", GalleryFile{}, nil, nil},
		{"GalleryChapterDto", GalleryChapter{}, nil, nil},
		{"AudioDto", Audio{}, contextTags, nil},
		{"AudioFileDto", AudioFile{}, nil, nil},
		{"AudioTrackDto", AudioTrack{}, nil, nil},
		{"TextDocumentDto", Text{}, contextTags, nil},
		{"TextFileDto", TextFile{}, nil, nil},
		{"TextContentDto", TextContent{}, nil, nil},
		{"GroupDto", Group{}, nil, nil},
		{"GroupItemDto", GroupItem{}, nil, nil},
		{"GroupPlaybackManifestItemDto", PlaybackItem{}, nil, nil},
		{"DynamicGroupSourceDto", DynamicGroupSource{}, nil, nil},
		{"SegmentDto", Segment{}, nil, []string{"hostTitle", "performerId", "performerName", "refLabel"}},
		{"SegmentRecordDto", Segment{}, nil, nil},
		{"SegmentDistinctValueDto", ValueCount{}, nil, nil},
		{"ResolvedSpan", Span{}, nil, nil},
		{"VideoResolvedSpansDto", SpanSet{}, nil, nil},
		{"ResolvedSpanDetailDto", SpanDetail{}, nil, nil},
		{"ResolvedSpanIntervalDto", SpanInterval{}, nil, nil},
		{"SegmentSpanSearchResultItemDto", FoundSpan{}, []string{"coverVersion"}, nil},
		{"SegmentSpanReferenceDto", SpanReference{}, nil, nil},
		{"SegmentSpanSearchResponseDto", SpanPage{}, []string{"page", "perPage"}, nil},
		{"SegmentSpanCountResponseDto", SpanTotals{}, nil, nil},
		{"DuplicateAutoSelectResult", KeepersSelected{}, nil, nil},
		{"DuplicateResolveResult", DuplicatesQueued{}, nil, nil},
		{"FileHealthRunStarted", FileHealthStarted{}, nil, nil},
		{"SavedFilterDto", SavedFilter{}, nil, nil},
		{"BookmarkStateDto", Bookmark{}, nil, nil},
		{"DetectionDto", Detection{}, nil, nil},
		{"VideoShotDto", Shot{}, nil, nil},
		{"VideoShotSetDto", ShotSet{}, nil, nil},
		{"AiRunDto", AIRun{}, nil, nil},
		{"AiRunFacetsDto", AIRunFacets{}, nil, nil},
		{"AiRunSourceFacetDto", AIRunSource{}, nil, nil},
		{"AiRunModelFacetDto", AIRunModel{}, nil, nil},
		{"EmbeddingDto", Embedding{}, nil, nil},
		{"EmbeddingSearchResultDto", EmbeddingMatch{}, nil, nil},
		{"AiDataSummaryDto", AIDataSummary{}, nil, nil},
		{"AiDataSummaryItemDto", AIDataCount{}, nil, nil},
		{"FaceDto", Face{}, nil, nil},
		{"FaceTopSuggestionDto", FaceMatch{}, nil, nil},
		{"FaceSuggestionDto", FaceSuggestion{}, nil, nil},
		{"FaceSuggestionEvidenceDto", FaceEvidence{}, nil, nil},
		{"FaceMergedFaceDto", MergedFace{}, nil, nil},
		{"FaceDeleteImpactDto", FaceDeleteImpact{}, nil, nil},
		{"FaceAppearanceDto", FaceAppearance{}, nil, nil},
		{"FaceHostFaceDto", HostFace{}, nil, nil},
		{"FaceSimilarDto", SimilarFace{}, nil, nil},
		{"FaceCapabilitiesDto", FaceCapabilities{}, nil, nil},
		{"FaceBatchOperationResultDto", FaceTopLinkResult{}, nil, nil},
		{"FaceBatchLinkResultDto", FaceLinkResult{}, nil, nil},
		{"FaceBatchSkippedDto", FaceSkipped{}, nil, nil},
		{"FaceBatchFailedDto", FaceFailed{}, nil, nil},
		{"FaceHostTrackDto", FaceTrack{}, nil, nil},
		{"FaceOccurrenceSplitResultDto", FaceSplit{}, nil, nil},
		{"FaceNotPresentResultDto", FaceRemoval{}, nil, nil},
		{"FaceMoveAppearancesOutcomeDto", FaceMoved{}, nil, nil},
		{"FaceReviewItemDto", FaceReviewItem{}, nil, nil},
		{"FaceReviewSupport", FaceSupport{}, nil, nil},
		{"HeldFace", HeldFaceEvidence{}, nil, nil},
		{"HeldFaceReviewRow", HeldFace{}, nil, nil},
		{"AssignmentEvidence", FaceAssignment{}, nil, nil},
		{"AssignmentExample", AssignmentSample{}, nil, nil},
		{"FaceImageSourcesDto", FaceImageSources{}, nil, nil},
		{"FaceImageSourceDto", FaceImageSource{}, nil, nil},
		{"FaceCoverStateDto", FaceCover{}, nil, nil},
		{"ExtensionInfo", Extension{}, nil, nil},
		{"JobInfo", ExtensionJob{}, nil, nil},
		{"ExtensionExternalDependency", ExternalDependency{}, []string{"optional", "settingsKey"}, nil}, // always null
		{"ExtensionSettingManifest", ExtensionSetting{}, nil, nil},
		{"DependencyProblem", ExtensionProblem{}, nil, nil},
		{"UIExtensionBundle", ExtensionUIBundle{}, nil, nil},
		{"PluginDto", Plugin{}, nil, nil},
		{"PluginTaskDto", PluginTask{}, nil, nil},
		{"PluginSettingSchemaDto", PluginSetting{}, nil, nil},
		{"DashboardDto", Dashboard{}, nil, nil},
		{"DashboardSummaryDto", DashboardSummary{}, nil, nil},
		{"DashboardViewDto", DashboardView{}, nil, nil},
		{"DashboardWidgetDto", DashboardWidget{}, nil, nil},
		{"DashboardWidgetLayoutDto", DashboardLayout{}, nil, nil},
		{"SegmentDisplayProfileDto", DisplayProfile{}, nil, nil},
		{"SegmentDisplayRuleDto", DisplayRule{}, nil, nil},
		{"SegmentDisplayRulesSavedDto", SavedDisplayRules{}, nil, nil},
		{"ScrapeAttemptDto", ScrapeAttempt{}, nil, nil},
		{"CustomFieldDefinitionDto", CustomField{}, nil, nil},
		{"TagGroupDto", TagGroup{}, nil, nil},
		{"TagApplicationDto", TagApplication{}, nil, nil},
		{"VideoHistoryDto", History{}, nil, nil},
		{"InteractionEventDto", InteractionEvent{}, nil, nil},
		{"PlaybackIntervalDto", PlaybackInterval{}, nil, nil},
		{"VideoPlaybackSessionDto", PlaybackSession{}, nil, nil},
		{"EntityEngagementDto", Engagement{}, nil, nil},
		{"StatsDto", Stats{}, []string{ // how much was watched, and the AI results
			"totalPlayDuration", "videoPlayCount", "audioPlayCount", "textReadCount", "imageViewCount", "segmentViewCount",
			"videoCompleteCount", "audioCompleteCount", "textCompleteCount", "imageCompleteCount", "segmentCompleteCount",
			"videoConsumedSeconds", "audioConsumedSeconds", "textConsumedSeconds", "imageConsumedSeconds", "segmentConsumedSeconds",
			"totalLikes", "totalDerivedLikes", "totalFavorites", "tagApplicationCount",
			"faceCount", "faceAppearanceCount", "embeddingCount", "detectionCount", "aiRunCount",
		}, nil},
		{"SystemStatusDto", Status{}, []string{"appDir", "configFile", "databasePath"}, nil},
		{"MetadataServerVideoMatchDto", MetadataServerVideo{}, nil, nil},
		{"MetadataServerPerformerMatchDto", MetadataServerPerformer{}, nil, nil},
		{"MetadataServerStudioMatchDto", MetadataServerStudio{}, nil, nil},
		{"MetadataServerTagMatchDto", MetadataServerTag{}, nil, nil},
		{"VideoCoverComparisonDto", CoverComparison{}, nil, nil},
		{"DuplicateGroupView", DuplicateGroup{}, nil, nil},
		{"DuplicateGroupCounts", DuplicateGroupCounts{}, nil, nil},
		{"FileHealthCheckInfo", FileHealthCheck{}, nil, nil},
		{"FileHealthFixInfo", FileHealthFix{}, nil, nil},
		{"FileHealthCheckSettingsView", FileHealthSetting{}, nil, nil},
		{"FileHealthRunInfo", FileHealthRun{}, nil, nil},
		{"FileHealthRunCheckInfo", FileHealthRunCheck{}, nil, nil},
		{"FileHealthIssueView", FileHealthIssue{}, nil, nil},
		{"FileHealthLastFix", FileHealthLastFix{}, nil, nil},
		{"FileHealthSummary", FileHealthSummary{}, nil, nil},
		{"FileHealthCheckSummary", FileHealthCheckSummary{}, nil, nil},
		{"FileHealthCheckCoverage", FileHealthCheckCoverage{}, nil, nil},
		{"FileHealthCoverageCount", FileHealthCoverage{}, nil, nil},
		{"FileHealthPace", FileHealthPace{}, nil, nil},
		{"FileHealthFixResult", FileHealthFixResult{}, nil, nil},
		{"FileHealthSkippedIssue", FileHealthSkip{}, nil, nil},
		{"FileHealthDiagnosticsResponse", FileHealthDiagnostics{}, nil, nil},
		{"FfmpegCapabilities", FFmpegCapabilities{}, nil, nil},
		{"DownloaderDescriptorDto", Downloader{}, nil, nil},
		{"DownloaderMatchDto", DownloaderMatch{}, nil, nil},
		{"DownloaderQualityOptionDto", DownloadQuality{}, nil, nil},
		{"HttpsStatusDto", HTTPSStatus{}, nil, nil},
		{"RestoreBackupResultDto", RestoredDatabase{}, nil, nil},
		{"DatabaseMigrationResultDto", DatabaseMigration{}, nil, nil},
		{"WipeResultDto", WipedDatabase{}, nil, nil},
		{"StashPreviewResult", StashPreview{}, []string{"isValid", "error"}, nil},
		{"StashImportResult", StashLibrary{}, nil, nil},
		{"UpdateStatusDto", UpdateStatus{}, nil, nil},
		{"UpdateLatestDto", Release{}, nil, nil},
		{"UpdatesConfigDto", UpdateSettings{}, nil, nil},
		{"UpdateActionResultDto", UpdateAction{}, nil, nil},
		{"VideoListEntryDto", VideoListEntry{}, nil, nil},
	} {
		s, ok := schemas[c.schema].(map[string]any)
		if !ok {
			t.Errorf("%s is not in the document", c.schema)
			continue
		}
		props, _ := s["properties"].(map[string]any)
		read := map[string]bool{}
		readKeys(reflect.TypeOf(c.typ), read)
		var missing, unknown []string
		for k := range props {
			if !read[k] && !slices.Contains(c.unread, k) {
				missing = append(missing, k)
			}
		}
		for k := range read {
			if _, ok := props[k]; !ok && !slices.Contains(c.extra, k) {
				unknown = append(unknown, k)
			}
		}
		slices.Sort(missing)
		slices.Sort(unknown)
		if len(missing) > 0 {
			t.Errorf("%s -> %T: not read: %q", c.schema, c.typ, missing)
		}
		if len(unknown) > 0 {
			t.Errorf("%s -> %T: Cove sends no %q", c.schema, c.typ, unknown)
		}
	}
}

const (
	noServer    = "the rig has no metadata server"
	noExtension = "needs an extension that signs in"
	noScraper   = "the rig has no scraper"
	outside     = "asks a server outside the rig"
)

// notLive are the calls no live test makes, and why.
var notLive = map[string]string{
	"CancelExternalLink":                noExtension,
	"CheckForUpdate":                    outside,
	"InstallExtension":                  outside,
	"InstallExtensionFromURL":           "needs a server the rig can download from; InstallExtensionFromZIP takes the same path",
	"RegistryCategories":                outside,
	"RegistryDependencies":              outside,
	"RegistryExtension":                 outside,
	"RegistryUpdates":                   outside,
	"RunExtensionJob":                   noExtension,
	"SearchRegistry":                    outside,
	"SetExtensionData":                  noExtension,
	"ConfirmExternalLink":               noExtension,
	"FetchMetadataServerPerformers":     noServer,
	"FetchMetadataServerStudios":        noServer,
	"ImportPerformerFromMetadataServer": noServer,
	"ImportStudioFromMetadataServer":    noServer,
	"ImportVideoFromMetadataServer":     noServer,
	"PreviewExternalLink":               noExtension,
	"RedeemLoginCode":                   noExtension,
	"RedeemSetupToken":                  "the rig is set up without a setup token",
	"RemoveExternalLink":                noExtension,
	"RemoveUserExternalLink":            noExtension,
	"ScrapeFragment":                    noScraper,
	"ScrapeName":                        noScraper,
	"ScrapePerformer":                   noScraper,
	"StartFingerprintSync":              outside,
	"StartPerformerMetadataServerBatch": noServer,
	"StartStudioMetadataServerBatch":    noServer,
	"SubmitPerformerDraft":              noServer,
	"SubmitStudioDraft":                 noServer,
	"SubmitTagDraft":                    noServer,
	"SubmitVideoDraft":                  noServer,
	"SubmitVideoFingerprints":           noServer,
}

// Every call has a test against a stub, and one against a real Cove or a
// reason why not.
func TestEveryCallIsTested(t *testing.T) {
	var unit, live strings.Builder
	files, _ := filepath.Glob("*_test.go")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(f, "integration_") {
			live.Write(b)
		} else {
			unit.Write(b)
		}
	}
	typ := reflect.TypeFor[*Client]()
	for i := range typ.NumMethod() {
		name := typ.Method(i).Name
		called := regexp.MustCompile(`\.` + name + `\(`).MatchString
		if !called(unit.String()) {
			t.Errorf("%s: no unit test calls it", name)
		}
		switch inLive := called(live.String()); {
		case !inLive && notLive[name] == "":
			t.Errorf("%s: no live test calls it, and notLive has no reason", name)
		case inLive && notLive[name] != "":
			t.Errorf("%s: notLive lists it, but a live test calls it", name)
		}
	}
}
