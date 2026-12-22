package cove

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"
	"time"
)

// fill sets every exported field, so that encoding shows every key a Go
// input type can send.
func fill(v reflect.Value) {
	if v.Type() == reflect.TypeFor[json.RawMessage]() {
		v.SetBytes([]byte("1"))
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i))
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("k").Convert(v.Type().Key()), reflect.Zero(v.Type().Elem()))
	case reflect.String:
		v.SetString("1")
	case reflect.Int, reflect.Int64:
		v.SetInt(1)
	case reflect.Float64:
		v.SetFloat(1)
	case reflect.Bool:
		v.SetBool(true)
	}
}

// filledShareLink is a share link with a time, which fill cannot set.
type filledShareLink struct{}

func (filledShareLink) MarshalJSON() ([]byte, error) {
	return json.Marshal(ShareLinkCreate{EntityKind: KindVideo, EntityIDs: []int{1}, ExpiresAt: time.Unix(1, 0), Password: "p"})
}

func sentKeys[T any](t *testing.T) map[string]bool {
	t.Helper()
	var v T
	fill(reflect.ValueOf(&v).Elem())
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	keys := map[string]bool{}
	for k := range m {
		keys[k] = true
	}
	return keys
}

// Every property of Cove's request type can be set from the Go type, and
// nothing the Go type sends is unknown to Cove. See docs/testing.md.
func TestInputTypesCoverTheSpec(t *testing.T) {
	schemas := specDoc["components"].(map[string]any)["schemas"].(map[string]any)
	for _, c := range []struct {
		schema string
		sent   map[string]bool
		skip   []string // set through another call, named in the reason
	}{
		{"VideoUpdateDto", sentKeys[VideoUpdate](t), []string{"clearFields"}}, // ClearVideoFields
		{"VideoCreateDto", sentKeys[VideoCreate](t), nil},
		{"EntityImageCoverSourceDto", sentKeys[ImageSource](t), nil},
		{"ScanOptionsDto", sentKeys[ScanOptions](t), nil},
		{"GenerateOptionsDto", sentKeys[GenerateOptions](t), nil},
		{"IdentifyOptionsDto", sentKeys[IdentifyOptions](t), nil},
		{"CleanOptionsDto", sentKeys[CleanOptions](t), nil},
		{"ExportOptionsDto", sentKeys[ExportOptions](t), nil},
		{"FingerprintEntryDto", sentKeys[Fingerprint](t), nil},
		{"CustomFieldDefinitionCreateDto", sentKeys[CustomFieldCreate](t), nil},
		{"CustomFieldDefinitionUpdateDto", sentKeys[CustomFieldUpdate](t), nil},
		{"CustomFieldDefinitionSyncDto", sentKeys[CustomFieldDefinition](t), nil},
		{"CustomFieldJsonPathDefinitionDto", sentKeys[CustomFieldJSONPath](t), nil},
		{"TagGroupCreateDto", sentKeys[TagGroupCreate](t), nil},
		{"TagGroupUpdateDto", sentKeys[TagGroupUpdate](t), nil},
		{"TagApplicationCreateDto", sentKeys[TagApplicationCreate](t), nil},
		{"VideoMergeDto", sentKeys[mergeRequest](t), nil},
		{"VideoMergeFileHandlingDto", sentKeys[mergeFiles](t), nil},
		{"VideoMergeMetadataDto", sentKeys[MergeMetadata](t), nil},
		{"DuplicateSearchStartRequest", sentKeys[DuplicateSearchOptions](t), nil},
		{"DuplicateKeeperRule", sentKeys[KeeperRule](t), nil},
		{"DuplicateAutoSelectRequest", sentKeys[KeeperSelection](t), nil},
		{"DuplicateResolveRequest", sentKeys[DuplicateResolution](t), nil},
		{"BatchDeleteDto", sentKeys[VideoDeletion](t), []string{"ids"}}, // the ids argument
		{"TagCreateDto", sentKeys[TagCreate](t), nil},
		{"TagUpdateDto", sentKeys[TagUpdate](t), []string{"clearFields"}}, // ClearTagFields
		{"PerformerCreateDto", sentKeys[PerformerCreate](t), nil},
		{"PerformerUpdateDto", sentKeys[PerformerUpdate](t), []string{"clearFields"}}, // ClearPerformerFields
		{"StudioCreateDto", sentKeys[StudioCreate](t), nil},
		{"StudioUpdateDto", sentKeys[StudioUpdate](t), []string{"clearFields"}},                      // ClearStudioFields
		{"BulkVideoUpdateDto", sentKeys[VideoBulkUpdate](t), []string{"ids", "clearFields"}},         // the ids argument; Clear and ClearCustomFields
		{"BulkTagUpdateDto", sentKeys[TagBulkUpdate](t), []string{"ids"}},                            // the ids argument
		{"BulkPerformerUpdateDto", sentKeys[PerformerBulkUpdate](t), []string{"ids", "clearFields"}}, // the ids argument; Clear and ClearCustomFields
		{"BulkStudioUpdateDto", sentKeys[StudioBulkUpdate](t), []string{"ids"}},                      // the ids argument
		{"MetadataServerVideoImportRequestDto", sentKeys[VideoImport](t), nil},
		{"PerformerScrapeRequestDto", sentKeys[PerformerScrape](t), nil},
		{"PerformerApplyScrapedRequestDto", sentKeys[ScrapeApply](t), []string{"scraped"}}, // the scraped argument
		{"ScrapedPerformerDto", sentKeys[ScrapedPerformer](t), nil},
		{"MetadataServerPerformerImportRequestDto", sentKeys[PerformerImport](t), nil},
		{"MetadataServerStudioImportRequestDto", sentKeys[StudioImport](t), nil},
		{"MetadataServerTagImportRequestDto", sentKeys[TagImport](t), nil},
		{"GroupCreateDto", sentKeys[GroupCreate](t), nil},
		{"GroupUpdateDto", sentKeys[GroupUpdate](t), []string{"clearFields"}},                               // ClearGroupFields
		{"BulkGroupUpdateDto", sentKeys[GroupBulkUpdate](t), []string{"ids"}},                               // the ids argument
		{"GroupItemCreateDto", sentKeys[GroupItemCreate](t), []string{"orderIndex", "videoId", "hostType"}}, // Position; Cove reads hostId and the kind
		{"GroupItemUpdateDto", sentKeys[groupItemPut](t), nil},
		{"GroupItemSpanInputDto", sentKeys[GroupSpan](t), nil},
		{"GroupQueryUpdateDto", sentKeys[GroupQuery](t), nil},
		{"AddSubGroupDto", sentKeys[SubGroupOptions](t), []string{"subGroupId"}}, // the subID argument
		{"ImageCreateDto", sentKeys[ImageCreate](t), nil},
		{"ImageUpdateDto", sentKeys[ImageUpdate](t), []string{"clearFields"}}, // ClearImageFields
		{"BulkImageUpdateDto", sentKeys[ImageBulkUpdate](t), []string{"ids"}}, // the ids argument
		{"GalleryCreateDto", sentKeys[GalleryCreate](t), nil},
		{"GalleryUpdateDto", sentKeys[GalleryUpdate](t), []string{"clearFields"}}, // ClearGalleryFields
		{"BulkGalleryUpdateDto", sentKeys[GalleryBulkUpdate](t), []string{"ids"}}, // the ids argument
		{"AudioCreateDto", sentKeys[AudioCreate](t), nil},
		{"AudioUpdateDto", sentKeys[AudioUpdate](t), []string{"clearFields"}},                // ClearAudioFields
		{"BulkAudioUpdateDto", sentKeys[AudioBulkUpdate](t), []string{"ids", "clearFields"}}, // the ids argument; Clear and ClearCustomFields
		{"TextDocumentCreateDto", sentKeys[TextCreate](t), nil},
		{"TextDocumentUpdateDto", sentKeys[TextUpdate](t), []string{"clearFields"}}, // ClearTextFields
		{"BulkTextDocumentUpdateDto", sentKeys[TextBulkUpdate](t), []string{"ids"}}, // the ids argument
		{"GalleryChapterUpdateDto", sentKeys[GalleryChapterUpdate](t), nil},
		{"SegmentCreateDto", sentKeys[SegmentCreate](t), nil},
		{"SegmentUpdateDto", sentKeys[segmentPut](t), nil},
		{"SegmentSpanDerivedQueryDto", sentKeys[SpanQuery](t), nil},
		{"SegmentSpanOperandDto", sentKeys[SpanOperand](t), nil},
		{"CreateUserRequest", sentKeys[UserCreate](t), nil},
		{"UpdateUserRequest", sentKeys[UserUpdate](t), nil},
		{"CreateInviteRequest", sentKeys[InviteCreate](t), nil},
		{"UpdateRoleRequest", sentKeys[RoleUpdate](t), nil},
		{"CreateContentRuleRequest", sentKeys[ContentRuleCreate](t), nil},
		{"UpdateContentRuleRequest", sentKeys[ContentRuleUpdate](t), nil},
		{"CreateShareLinkRequest", sentKeys[filledShareLink](t), nil},
		{"FileHealthCheckSettingsUpdate", sentKeys[FileHealthSettingUpdate](t), nil},
		{"FileHealthRunRequest", sentKeys[FileHealthOptions](t), nil},
		{"FileHealthIssueFilter", sentKeys[FileHealthFilter](t), nil},
		{"DownloaderStartRequestDto", sentKeys[Download](t), nil},
		{"DownloaderBatchItemDto", sentKeys[BatchDownload](t), []string{"createEntityIfMissing"}},
		{"DownloaderBatchFollowUpDto", sentKeys[DownloadFollowUp](t), nil},
		{"ImportRequest", sentKeys[StashImport](t), nil},
		{"UpdatesConfigDto", sentKeys[UpdateSettings](t), nil},
		{"VideoSplitFileDto", sentKeys[SplitOptions](t), []string{"fileId"}}, // the fileID argument
		{"VideoSplitMetadataDto", sentKeys[SplitMetadata](t), nil},
		{"CreateRoleRequest", sentKeys[RoleCreate](t), nil},
		{"CreateEntityOverrideRequest", sentKeys[AccessOverrideCreate](t), nil},
		{"VideoCutRequestDto", sentKeys[EncodeOptions](t), []string{"videos"}}, // the cuts argument
		{"VideoCutItemDto", sentKeys[VideoCut](t), nil},
		{"VideoConversionRequestDto", sentKeys[ConversionOptions](t), []string{"videoIds"}}, // the videoIDs argument
		{"ReviewVideoAlignment", sentKeys[AlignmentReview](t), nil},
		{"VideoSetPrimaryFileDto", sentKeys[PrimaryFileChange](t), nil},
		{"DetectionCreateDto", sentKeys[DetectionDefinition](t), nil},
		{"DetectionUpdateDto", sentKeys[DetectionDefinition](t), nil},
		{"EmbeddingSearchRequestDto", sentKeys[EmbeddingSearch](t), nil},
		{"AiDataSelectorDto", sentKeys[AIDataScope](t), nil},
		{"AiDataPurgeRequestDto", sentKeys[AIDataPurge](t), nil},
		{"FaceCreateDto", sentKeys[FaceDefinition](t), nil},
		{"FaceUpdateDto", sentKeys[FaceDefinition](t), nil},
		{"FaceLinkDto", sentKeys[faceLink](t), nil},
		{"FaceSuggestionDecisionDto", sentKeys[FaceDecision](t), nil},
		{"FaceBatchLinkTopSuggestionDto", sentKeys[FaceTopLinks](t), nil},
		{"FaceBatchLinkDto", sentKeys[FaceLinks](t), nil},
		{"FaceSplitDto", sentKeys[FaceMove](t), nil},
		{"FaceMoveAppearancesDto", sentKeys[faceMoves](t), nil},
		{"FaceMoveAppearancesHostDto", sentKeys[FaceMove](t), nil},
		{"RegistryInstallRequest", sentKeys[ExtensionInstall](t), nil},
		{"RegistryUninstallRequest", sentKeys[ExtensionUninstall](t), nil},
		{"PlaybackIntervalsRequestDto", sentKeys[PlaybackReport](t), nil},
		{"DashboardWidgetDto", sentKeys[DashboardWidget](t), nil},
		{"DashboardWidgetLayoutDto", sentKeys[DashboardLayout](t), nil},
		{"SegmentDisplayProfileCreateDto", sentKeys[DisplayProfileCreate](t), nil},
		{"SegmentDisplayRuleCreateDto", sentKeys[DisplayRuleCreate](t), nil},
		{"SegmentDisplayRuleReplaceItemDto", sentKeys[DisplayRuleDefinition](t), nil},
		{"SavedFilterCreateDto", sentKeys[SavedFilterCreate](t), nil},
		{"SavedFilterUpdateDto", sentKeys[SavedFilterUpdate](t), nil},
		{"CreateScrapeAttemptDto", sentKeys[ScrapeAttemptCreate](t), []string{"inputKind"}}, // from which input is set
		{"ApplyVideoScrapeAttemptDto", sentKeys[ScrapeAttemptApply](t), nil},
		{"MetadataServerTagBatchTagRequestDto", sentKeys[MetadataServerBatch](t), nil},
		{"MetadataServerPerformerBatchTagRequestDto", sentKeys[MetadataServerBatch](t), nil},
		{"MetadataServerStudioBatchTagRequestDto", sentKeys[MetadataServerBatch](t), []string{"createParentStudios"}}, // from SkipParents
	} {
		s, ok := schemas[c.schema].(map[string]any)
		if !ok {
			t.Fatalf("%s is not in the spec", c.schema)
		}
		props := s["properties"].(map[string]any)
		skip := map[string]bool{}
		for _, k := range c.skip {
			skip[k] = true
		}
		var missing, unknown []string
		for k := range props {
			if !c.sent[k] && !skip[k] {
				missing = append(missing, k)
			}
		}
		for k := range c.sent {
			if _, ok := props[k]; !ok {
				unknown = append(unknown, k)
			}
		}
		sort.Strings(missing)
		sort.Strings(unknown)
		if len(missing) > 0 {
			t.Errorf("%s: cannot be set: %v", c.schema, missing)
		}
		if len(unknown) > 0 {
			t.Errorf("%s: unknown to Cove: %v", c.schema, unknown)
		}
	}
}
