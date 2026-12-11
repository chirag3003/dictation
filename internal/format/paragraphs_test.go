package format_test

import (
	"strings"
	"testing"

	"github.com/chirag3003/dictation/internal/format"
)

func TestParagraphsLeaveShortTextAlone(t *testing.T) {
	for _, s := range []string{
		"Send the report to Priya before lunch.",
		"Hey Chirag, how are you?",
		"Thanks for your help with the release, it went well. Let me know if you need anything. Thanks.",
		"Things to pack:\n- tent\n- stove",
		"Pick a color: red, white or blue.",
		"First class is full. Second class is available.",
	} {
		if got := format.Paragraphs(s); got != s {
			t.Errorf("format.Paragraphs(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestStyleFormatting(t *testing.T) {
	for _, tc := range []struct {
		layout   func(string) string
		in, want string
	}{
		{format.Email, "See attached. Regards,\nLee", "See attached.\n\nRegards,\nLee"},
		{format.Chat, "See you at 3 p.m.", "See you at 3 p.m."},
		{format.Chat, "I'm ready.", "I'm ready"},
		{format.Chat, "Ready?", "Ready?"},
		{format.Tasks, "Get milk\nCall Sam", "- Get milk\n- Call Sam"},
		{format.Paragraphs, "First open the box second remove the lid third check the seal.", "1. Open the box.\n2. Remove the lid.\n3. Check the seal."},
	} {
		if got := tc.layout(tc.in); got != tc.want || tc.layout(got) != got {
			t.Errorf("%q -> %q; want stable %q", tc.in, got, tc.want)
		}
	}
}

func TestParagraphsPutGreetingAndSignOffOnTheirOwnLines(t *testing.T) {
	in := "Hi Sam, thanks for the update on the launch. I'll review the draft tomorrow and send you my notes by the end of the day. Best, Priya."
	want := "Hi Sam,\n\nThanks for the update on the launch. I'll review the draft tomorrow and send you my notes by the end of the day.\n\nBest,\nPriya"
	if got := format.Paragraphs(in); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestParagraphsSplitLongTextAtTopicShifts(t *testing.T) {
	in := "I want to create a platform for small businesses to help them launch their website. It should be very simple and need no technical knowledge. " +
		"Current solutions like Wix are too complicated for non-tech business owners. They want something they can launch quickly. " +
		"Now, to implement this, we will have multiple web templates that our AI agent customizes. The templates are picked from the user's requirements. " +
		"It should be as easy as chatting with a bot on WhatsApp."
	got := format.Paragraphs(in)
	paras := strings.Split(got, "\n\n")
	if len(paras) < 2 {
		t.Fatalf("got one paragraph: %q", got)
	}
	found := false
	for _, p := range paras[1:] {
		found = found || strings.HasPrefix(p, "Now, to implement this")
	}
	if !found {
		t.Errorf("no paragraph starts at the topic shift %q:\n%s", "Now,", got)
	}
	for _, p := range paras {
		if n := len(strings.Fields(p)); n < 12 {
			t.Errorf("paragraph of %d words is too short: %q", n, p)
		}
	}
	if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(in), " ") {
		t.Errorf("Paragraphs changed the words:\n%s", got)
	}
}

func TestParagraphsKeepARunOnSentenceWhole(t *testing.T) {
	in := strings.Repeat("and then we talked about the plan ", 20) + "today."
	if got := format.Paragraphs(in); strings.Contains(got, "\n") {
		t.Errorf("split inside a sentence: %q", got)
	}
}

func TestParagraphsDoNotSplitAfterAbbreviations(t *testing.T) {
	in := "Hi Dr. Rao, I wanted to follow up on the results e.g. the blood work from Monday. " +
		"The lab said they would send them by Friday. Could you share them with me when they arrive? " +
		"Also, I would like to book a follow-up appointment for next week if you have a slot. Thank you so much."
	for _, p := range strings.Split(format.Paragraphs(in), "\n") {
		if strings.HasPrefix(p, "Rao") || strings.HasPrefix(p, "The blood") {
			t.Errorf("split after an abbreviation: %q", format.Paragraphs(in))
		}
	}
}

func TestParagraphsSplitALongBlockTheModelLeftWhole(t *testing.T) {
	body := "I want to create a platform for small businesses to help them launch their website. It should be very simple and need no technical knowledge. " +
		"Current solutions like Wix are too complicated for non-tech business owners. They want something they can launch quickly. " +
		"Now, to implement this, we will have multiple web templates that our AI agent customizes. The templates are picked from the user's requirements. " +
		"It should be as easy as chatting with a bot on WhatsApp."
	got := format.Paragraphs("Hi Sam,\n\n" + body + "\n\nBest,\nPriya")
	if !strings.HasPrefix(got, "Hi Sam,\n\nI want") || !strings.HasSuffix(got, "\n\nBest,\nPriya") {
		t.Fatalf("greeting or sign-off moved: %q", got)
	}
	if !strings.Contains(got, ".\n\nNow, to implement this") {
		t.Errorf("long block not split: %q", got)
	}
}

func TestParagraphsLeaveListsAlone(t *testing.T) {
	in := "Things to pack for the trip next week, which is going to be a long one in the mountains with the whole team and their families, so plan well:\n- tent\n- stove"
	if got := format.Paragraphs(in); got != in {
		t.Errorf("got %q", got)
	}
}

func TestPostParagraphsGiveAShortPostShortParagraphs(t *testing.T) {
	in := "Wispr Flow doesn't work on Linux, so I built my own dictation app. It runs fully offline on your own machine. " +
		"Now it picks a style for each app, so email reads like email and posts read like posts. Also, it's open source and free to try."
	want := "Wispr Flow doesn't work on Linux, so I built my own dictation app. It runs fully offline on your own machine.\n\n" +
		"Now it picks a style for each app, so email reads like email and posts read like posts.\n\n" +
		"Also, it's open source and free to try."
	if got := format.PostParagraphs(in); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestPostParagraphsLeaveAOneLinerAlone(t *testing.T) {
	for _, s := range []string{
		"Excited to share that I joined Acme today.",
		"Big news. We shipped it.",
	} {
		if got := format.PostParagraphs(s); got != s {
			t.Errorf("format.PostParagraphs(%q) = %q, want it unchanged", s, got)
		}
	}
}

func TestParagraphsTakeASignOffRunIntoTheLastSentence(t *testing.T) {
	in := "Hi Sam, thanks for the update. Can we move tomorrow's meeting to five? There are two things I would like to discuss with you, the deadline and the start date regards Chirag."
	want := "Hi Sam,\n\nThanks for the update. Can we move tomorrow's meeting to five? There are two things I would like to discuss with you, the deadline and the start date.\n\nRegards,\nChirag"
	if got := format.Paragraphs(in); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestParagraphsFinishAMessageTheModelHalfLaidOut(t *testing.T) {
	in := "Hi Sam,\n\nThanks for the update. Can we move tomorrow's meeting to five? We should discuss the following things: the budget, the deadline. Thank you, Chirag."
	want := "Hi Sam,\n\nThanks for the update. Can we move tomorrow's meeting to five? We should discuss the following things:\n\n- the budget\n- the deadline\n\nThank you,\nChirag"
	if got := format.Paragraphs(in); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestParagraphsTurnAnInlineListAfterAColonIntoBullets(t *testing.T) {
	in := "Hi Sam, there are a few things to bring tomorrow: the laptop, the charger and the printed slides. See you at the office at ten."
	want := "Hi Sam,\n\nThere are a few things to bring tomorrow:\n\n- the laptop\n- the charger\n- the printed slides\n\nSee you at the office at ten."
	if got := format.Paragraphs(in); got != want {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func TestParagraphsKeepAColonBeforeProse(t *testing.T) {
	in := "Here is the thing: we can't ship this week because the build is broken and the tests fail on the release branch."
	if got := format.Paragraphs(in); got != in {
		t.Fatalf("got %q, want it unchanged", got)
	}
}
