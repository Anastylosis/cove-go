package cove

import (
	"maps"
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

// outputType is a Go type and the schema of what it is read from: unread are
// the properties nobody reads, extra the names only another schema has.
type outputType struct {
	schema string
	typ    any
	unread []string
	extra  []string
}

func outputTypes() []outputType {
	schemas := specSchemas()
	contextTags := []string{"contextTagApplications"} // TagApplications
	tagKeys := []string{}                             // Tag reads three schemas: what one lacks another has
	for _, k := range []string{"TagDto", "TagDetailDto", "TagListDto"} {
		for p := range schemas[k].(map[string]any)["properties"].(map[string]any) {
			tagKeys = append(tagKeys, p)
		}
	}
	return []outputType{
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
		{"VideoRemoteIdDto", RemoteID{}, nil, nil},
		{"TagRemoteIdDto", RemoteID{}, nil, nil},
		{"PerformerRemoteIdDto", RemoteID{}, nil, nil},
		{"StudioRemoteIdDto", RemoteID{}, nil, nil},
		{"TagGraphResponseDto", TagGraph{}, nil, nil},
		{"TagGraphNodeDto", TagGraphNode{}, nil, nil},
		{"TagGraphLinkDto", TagGraphLink{}, nil, nil},
		{"TagSegmentWallDto", TagSegment{}, nil, nil},
		{"PerformerCountryOptionDto", PerformerCountry{}, nil, nil},
		{"PerformerPairingsDto", PerformerPairings{}, nil, nil},
		{"PerformerPairingVideoDto", PairingVideo{}, nil, nil},
		{"PerformerPairingCoStarDto", PairingCoStar{}, nil, nil},
		{"ScrapedPerformerDto", ScrapedPerformer{}, nil, nil},
		{"EngagementInteractionDto", Interaction{}, nil, nil},
		{"VideoAggregate", Totals{}, nil, nil},
		{"ImageAggregate", Totals{}, nil, []string{"duration"}},
		{"GalleryAggregate", Totals{}, nil, []string{"duration"}},
		{"AudioAggregate", Totals{}, nil, nil},
		{"TextAggregate", Totals{}, nil, []string{"duration"}},
		{"SegmentAggregate", Totals{}, nil, []string{"fileSize"}},
		{"VideoCoverImageDto", CoverImage{}, nil, nil},
		{"DuplicateSearchListItem", DuplicateSearchSummary{}, nil, nil},
		{"DuplicateSearchStarted", DuplicateSearchStarted{}, nil, nil},
		{"DuplicateSearchSummary", DuplicateSearch{}, nil, nil},
		{"DuplicateKeeperRule", KeeperRule{}, nil, nil},
		{"CustomFieldJsonPathDefinitionDto", CustomFieldJSONPath{}, nil, nil},
		{"JobHistoryInfo", Job{}, nil, nil},
		{"JobReplayRequest", JobRequest{}, nil, nil},
		{"ConfigBackupResultDto", BackupInfo{}, nil, nil},
		{"BackupResultDto", BackupInfo{}, nil, nil},
		{"GenerateEstimateDto", GenerateEstimate{}, nil, nil},
		{"GenerateWorkCountDto", WorkCount{}, nil, nil},
		{"GenerateSegmentKindCountDto", SegmentCoverCount{}, nil, nil},
		{"LogEntry", LogEntry{}, nil, nil},
		{"GlobalSearchResponseDto", SearchResults{}, nil, nil},
		{"GlobalSearchGroupDto", SearchGroup{}, nil, nil},
		{"GlobalSearchItemDto", SearchItem{}, nil, nil},
		{"MetadataServerValidationResultDto", MetadataServerCheck{}, nil, nil},
		{"MetadataServerDto", MetadataServer{}, []string{"apiKey", "maxRequestsPerMinute"}, nil},
		{"ScraperSummaryDto", Scraper{}, nil, nil},
		{"LibraryFolderDto", LibraryFolder{}, nil, nil},
		{"DirectoryEntryDto", DirEntry{}, nil, nil},
		{"VideoMergeAssessmentDto", MergeAssessment{}, nil, nil},
		{"MetadataServerFingerprintDto", MetadataFingerprint{}, nil, nil},
		{"MetadataServerEntityCandidateDto", MetadataServerCandidate{}, nil, nil},
		{"MatchSignalDto", MatchSignal{}, nil, nil},
		{"MatchServerRecordDto", MatchServerRecord{}, nil, nil},
		{"MatchSourceErrorDto", MatchSourceError{}, nil, nil},
		{"VideoMatchResultDto", MatchResult{}, []string{"videoId"}, nil},
		{"EntityMatchResultDto", MatchResult{}, []string{"entityId", "entityType"}, nil},
		{"VideoMatchResultCandidateDto", MatchCandidate{}, nil, []string{"disambiguation", "name"}},
		{"EntityMatchResultCandidateDto", MatchCandidate{}, nil, []string{"date", "studioName", "title"}},
		{"EntityResearchQueuedDto", ResearchRun{}, nil, nil},
		{"VideoCutPreview", CutPreview{}, nil, nil},
		{"TimeRangeDto", TimeRange{}, nil, nil},
		{"VideoCutItemPreview", CutItem{}, nil, nil},
		{"VideoConversionJobStart", ConversionStart{}, nil, nil},
		{"VideoConversionEncoderInfo", Encoder{}, nil, nil},
		{"ResolveScrapeRelationsResultDto", ScrapeRelations{}, nil, nil},
		{"ScrapeRelationMatchDto", ScrapeRelation{}, nil, nil},
		{"FileHealthCatalog", FileHealthCatalog{}, nil, nil},
		{"BookmarkDto", Bookmark{}, nil, []string{"saved"}},
		{"ExtensionLoginMethod", LoginMethod{}, []string{"showOnLoginPage"}, nil},
		{"TagLookupDto", struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}{}, []string{"description", "color", "tagGroupId", "tagGroupName", "tagGroupColor", "tagGroupSortOrder", "sortName", "favorite", "hasImage"}, nil},
		{"VideoResearchPreviewDto", ResearchPreview[MetadataServerVideo]{}, nil, nil},
		{"EntityResearchPreviewDtoOfMetadataServerTagMatchDto", ResearchPreview[MetadataServerTag]{}, nil, nil},
		{"EntityResearchPreviewDtoOfMetadataServerPerformerMatchDto", ResearchPreview[MetadataServerPerformer]{}, nil, nil},
		{"EntityResearchPreviewDtoOfMetadataServerStudioMatchDto", ResearchPreview[MetadataServerStudio]{}, nil, nil},
	}
}

func specSchemas() map[string]any {
	return specDoc["components"].(map[string]any)["schemas"].(map[string]any)
}

// notTyped are the answers no Go type of its own reads, by a prefix of the
// schema's name, and why.
var notTyped = map[string]string{
	"PaginatedResponseOf":    "a page",
	"DuplicateGroupPage":     "a page",
	"FileHealthIssuePage":    "a page",
	"FileHealthStatusCounts": "part of a page",
	"CoveConfigDto":          "Config is Cove's own JSON",
	"FileHealthDiagnostics":  "the report is Cove's own JSON",
	"FileHealthContainer":    "the report is Cove's own JSON",
	"FileHealthFfprobe":      "the report is Cove's own JSON",
	"TagProvenanceDto":       "TagApplications has it",
	"UI":                     "ExtensionUI keeps the contributions as JSON",
	"ExtensionAction":        "ExtensionUI keeps the contributions as JSON",
	// Read by an unexported struct in the call, with the stub's answer for a test.
	"PerformerScrapePreviewDto":      "one property is read",
	"EntityRatingsDto":               "one property is read",
	"VideoIdsDto":                    "one property is read",
	"ImageIdsDto":                    "one property is read",
	"GroupPlaybackManifestDto":       "one property is read",
	"ResolvedSpanListDto":            "one property is read",
	"FileHealthSettingsView":         "one property is read",
	"RecomputeDerivedCountsResult":   "one property is read",
	"AiDataPurgeResultDto":           "one property is read",
	"FaceMoveAppearancesResultDto":   "one property is read",
	"DownloaderPreflightResponseDto": "both properties are results of the call",
}

// Every answer of an operation the client uses is in outputTypes or notTyped.
func TestEveryAnswerIsChecked(t *testing.T) {
	schemas := specSchemas()
	known := map[string]bool{}
	for _, c := range outputTypes() {
		known[c.schema] = true
	}
	used := map[string]bool{}
	var walk func(any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if ref, _ := v["$ref"].(string); ref != "" {
				name := ref[strings.LastIndex(ref, "/")+1:]
				why := slices.ContainsFunc(slices.Collect(maps.Keys(notTyped)), func(p string) bool { return strings.HasPrefix(name, p) })
				if used[name] {
					return
				}
				used[name] = true
				s, _ := schemas[name].(map[string]any)
				if s["properties"] != nil && !known[name] && !why {
					t.Errorf("%s is in an answer and in neither list", name)
				}
				if name != "CoveConfigDto" {
					walk(s)
				}
			}
			for _, x := range v {
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	paths := specDoc["paths"].(map[string]any)
	for op := range specUsed {
		method, path, _ := strings.Cut(op, " ")
		o, _ := paths[path].(map[string]any)[strings.ToLower(method)].(map[string]any)
		responses, _ := o["responses"].(map[string]any)
		for code, r := range responses {
			if strings.HasPrefix(code, "2") {
				walk(r)
			}
		}
	}
	if len(used) < 200 {
		t.Errorf("only %d answers found", len(used))
	}
	for p := range notTyped {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(used)), func(n string) bool { return strings.HasPrefix(n, p) }) {
			t.Errorf("notTyped: no answer is called %s…", p)
		}
	}
}

// What the Go types read is what Cove's document says it sends: a misspelt
// tag is unknown to Cove, and a property nobody reads is listed here.
func TestOutputTypesMatchTheSpec(t *testing.T) {
	schemas := specSchemas()
	for _, c := range outputTypes() {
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
