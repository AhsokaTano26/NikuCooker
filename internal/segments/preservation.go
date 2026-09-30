package segments

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
)

const manualStructureKey = "manual_structure"

func structureMetadata(metadata map[string]any) map[string]any {
	copy := make(map[string]any, len(metadata)+1)
	for key, value := range metadata {
		if key == "legacy_splice" || key == "legacy_splice_edited" {
			continue
		}
		copy[key] = value
	}
	copy[manualStructureKey] = true
	return copy
}

func sameSourceLanguage(records []Record, set *subtitle.Set) bool {
	for _, record := range records {
		if record.SourceLanguage != set.SourceLanguage {
			return false
		}
	}
	return true
}

// Keep the editor's structure after a split or merge. A changed target language
// invalidates its translations, but does not put the old artifact's rows back.
// Split text must be translated from the editor, where its actual boundaries
// are available, rather than borrowing a whole unsplit sentence's translation.
func updateStructuredLanguages(ctx context.Context, tx *sql.Tx, projectID string, records []Record, set *subtitle.Set) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, record := range records {
		if marker, _ := record.Metadata[manualStructureKey].(bool); !marker {
			encoded, err := json.Marshal(structureMetadata(record.Metadata))
			if err != nil {
				return err
			}
			if _, err = tx.ExecContext(ctx, `UPDATE segments SET metadata_json = ? WHERE project_id = ? AND id = ?`, string(encoded), projectID, record.ID); err != nil {
				return err
			}
		}
		if record.TargetLanguage == set.TargetLanguage {
			continue
		}
		record.TargetLanguage = set.TargetLanguage
		record.TranslatedText = nil
		record.TranslationConfidence = nil
		record.NeedsReview = true
		record.ReviewState = ReviewNone
		record.AddTag(subtitle.TagUntranslated)
		segment := record.ToSegment()
		segment.RecomputeCPS()
		tags, err := json.Marshal(orEmpty(record.Tags))
		if err != nil {
			return fmt.Errorf("segments: encode structured tags: %w", err)
		}
		_, err = tx.ExecContext(ctx, `UPDATE segments SET target_language = ?, translated_text = NULL,
   translation_confidence = NULL, cps = ?, needs_review = 1, review_state = 'none',
   trans_artifact_id = NULL, tags_json = ?, updated_at = ? WHERE project_id = ? AND id = ?`,
			set.TargetLanguage, segment.CPS, string(tags), now, projectID, record.ID)
		if err != nil {
			return fmt.Errorf("segments: update structured language: %w", err)
		}
	}
	return nil
}

// MarkManualStructure makes the persisted editor structure explicit.
func MarkManualStructure(metadata map[string]any) map[string]any { return structureMetadata(metadata) }

// HasManualStructure also recognises legacy splits, whose two untranslated
// halves retained the same source ordinal but had no explicit structure marker.
// Content must remain identical before an artifact can establish a legacy merge.
func HasManualStructure(current, incoming *subtitle.Set) bool {
	if current == nil {
		return false
	}
	marked := false
	legacySplit := false
	legacyMerge := false
	for _, line := range current.Segments {
		if marker, _ := line.Metadata[manualStructureKey].(bool); marker {
			marked = true
		}
		if value, _ := line.Metadata["legacy_splice_edited"].(bool); value {
			legacyMerge = true
		}
		legacySplice, _ := line.Metadata["legacy_splice"].(bool)
		if legacySplice && line.NeedsReview && line.TranslatedText == nil {
			for _, tag := range line.Tags {
				if tag == subtitle.TagUntranslated {
					legacySplit = true
				}
			}
		}
	}
	if incoming == nil {
		return marked || legacySplit || legacyMerge
	}
	if current.SourceLanguage != incoming.SourceLanguage {
		return false
	}
	if sourceContent(current.Segments) != sourceContent(incoming.Segments) {
		return false
	}
	if marked {
		return true
	}
	if sameStructure(current.Segments, incoming.Segments) {
		return false
	}
	return legacySplit || legacyMerge
}
func sameStructure(current, incoming []*subtitle.Segment) bool {
	if len(current) != len(incoming) {
		return false
	}
	for i, line := range current {
		if line.SourceText != incoming[i].SourceText {
			return false
		}
	}
	return true
}

// Join subtitle fragments with the same script-aware spacing used for words.
// Latin whitespace separates words and must survive source identity checks.
func sourceContent(lines []*subtitle.Segment) string {
	words := make([]subtitle.WordTimestamp, 0, len(lines))
	for _, line := range lines {
		text := strings.Join(strings.Fields(line.SourceText), " ")
		if text != "" {
			words = append(words, subtitle.WordTimestamp{Text: text})
		}
	}
	return subtitle.TextOf(words)
}
func sameRecordStructure(records []Record, set *subtitle.Set) bool {
	if len(records) != len(set.Segments) {
		return false
	}
	for i, record := range records {
		if record.SourceText != set.Segments[i].SourceText || record.SourceLanguage != set.Segments[i].SourceLanguage {
			return false
		}
	}
	return true
}

func legacyMetadata(metadata map[string]any, edited bool) map[string]any {
	copy := make(map[string]any, len(metadata)+1)
	for key, value := range metadata {
		copy[key] = value
	}
	copy["legacy_splice"] = true
	copy["legacy_splice_edited"] = edited
	return copy
}
func recordManualStructure(records []Record, set *subtitle.Set) bool {
	current := &subtitle.Set{SourceLanguage: set.SourceLanguage}
	for _, record := range records {
		segment := record.ToSegment()
		if record.legacySplice {
			segment.Metadata = legacyMetadata(segment.Metadata, record.IsEdited)
		}
		current.Segments = append(current.Segments, segment)
	}
	return HasManualStructure(current, set)
}
