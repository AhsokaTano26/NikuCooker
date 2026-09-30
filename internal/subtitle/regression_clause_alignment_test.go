package subtitle

import (
	"testing"

	"github.com/AhsokaTano26/NikuCooker/pkg/protocol"
)

// The incoming word completes the short tail after a comma. Rejecting that
// boundary based only on words already accumulated strands 明 on the old line.
func TestLengthSplitKeepsNextClauseTogether(t *testing.T) {
	opts := DefaultOptions()
	opts.MaxChars = 12
	lines, err := Build([]protocol.ASRSegment{asr(0, 3.5, "",
		word(0, 1.2, "まずは、"),
		word(1.2, 1.3, "明"),
		word(1.3, 3.5, "日の予定を話します。"),
	)}, "ja", "zh", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].SourceText != "まずは、" || lines[1].SourceText != "明日の予定を話します。" {
		t.Fatalf("next clause broken across cues: %s", describe(lines))
	}
	if lines[0].End != 1.2 || lines[1].Start != 1.2 {
		t.Fatalf("clause timing changed: %+v", lines)
	}
}

func TestFastPrefixDoesNotForceSentenceSplit(t *testing.T) {
	opts := DefaultOptions()
	opts.MaxChars = 80
	lines, err := Build([]protocol.ASRSegment{asr(0, 2.5, "",
		word(0, 1.1, "日本語の字幕を中国語へ自然に翻訳するための"),
		word(1.1, 1.15, "方"),
		word(1.15, 2.5, "法を説明します。"),
	)}, "ja", "zh", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].SourceText != "日本語の字幕を中国語へ自然に翻訳するための方法を説明します。" {
		t.Fatalf("transient source reading speed fragmented the sentence: %s", describe(lines))
	}
}

func TestQuotedWordDoesNotEndTheSentence(t *testing.T) {
	lines := buildOne(t, asr(0, 2.5, "",
		word(0, 1.2, "「明日」"),
		word(1.2, 1.3, "の"),
		word(1.3, 2.5, "予定です。"),
	))
	if len(lines) != 1 || lines[0].SourceText != "「明日」の予定です。" {
		t.Fatalf("quoted noun phrase was split: %s", describe(lines))
	}
}

func TestLongASRWordStillKeepsNaturalClauseBoundary(t *testing.T) {
	opts := DefaultOptions()
	opts.MaxChars = 12
	lines, err := Build([]protocol.ASRSegment{asr(0, 3.5, "",
		word(0, 1.2, "まずは、"),
		word(1.2, 1.3, "明"),
		word(1.3, 3.5, "日の予定を詳しく話します。"),
	)}, "ja", "zh", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].SourceText != "まずは、" || lines[1].SourceText != "明日の予定を詳しく話します。" {
		t.Fatalf("atomic word length overrode natural clause: %s", describe(lines))
	}
}

func TestSingleKanaDoesNotAttachAcrossClauseBoundary(t *testing.T) {
	opts := DefaultOptions()
	prefix := "それでは次の話題について、"
	opts.MaxChars = RuneCount(prefix)
	lines, err := Build([]protocol.ASRSegment{asr(0, 3, "",
		word(0, 1.2, prefix),
		word(1.2, 1.3, "か"),
		word(1.3, 3, "わいい猫の話をします。"),
	)}, "ja", "zh", opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0].SourceText != prefix || lines[1].SourceText != "かわいい猫の話をします。" {
		t.Fatalf("word's initial kana attached to preceding clause: %s", describe(lines))
	}
}

func TestSingleKanaDoesNotAttachAcrossPause(t *testing.T) {
	lines := buildOne(t, asr(0, 4.2, "",
		word(0, 1.2, "次の話題です"),
		word(3, 3.1, "か"),
		word(3.1, 4.2, "わいい猫ですね。"),
	))
	if len(lines) != 2 || lines[0].SourceText != "次の話題です" || lines[1].SourceText != "かわいい猫ですね。" {
		t.Fatalf("word's initial kana moved across silence: %s", describe(lines))
	}
}
