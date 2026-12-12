package providertest_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chirag3003/dictation/internal/provider/providertest"
)

func get(t *testing.T, url, key string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, string(b)
}

func TestListsModelsForTheRightKey(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("sk-good")
	s.SetModels("gpt-x", "whisper-1")
	resp, body := get(t, s.URL+"/v1/models", "sk-good")
	if resp.StatusCode != 200 || !strings.Contains(body, `"gpt-x"`) || !strings.Contains(body, `"whisper-1"`) {
		t.Fatalf("models = %d %s", resp.StatusCode, body)
	}
	if resp, _ := get(t, s.URL+"/v1/models", "sk-bad"); resp.StatusCode != 401 {
		t.Fatalf("bad key status = %d", resp.StatusCode)
	}
	reqs := s.Requests()
	if len(reqs) != 2 || reqs[0].Path != "/v1/models" || reqs[0].Key != "sk-good" {
		t.Fatalf("requests = %+v", reqs)
	}
}

func TestFailReturnsTheStatusAndMessage(t *testing.T) {
	s := providertest.New(t)
	s.Fail(429, "slow down")
	resp, body := get(t, s.URL+"/v1/models", "")
	if resp.StatusCode != 429 || !strings.Contains(body, "slow down") {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
	s.Fail(0, "")
	if resp, _ := get(t, s.URL+"/v1/models", ""); resp.StatusCode != 200 {
		t.Fatalf("after clearing, status = %d", resp.StatusCode)
	}
}

func TestStallHoldsUntilTheClientGivesUp(t *testing.T) {
	s := providertest.New(t)
	s.Stall(true)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", s.URL+"/v1/models", nil)
	if _, err := http.DefaultClient.Do(req); err == nil {
		t.Fatal("stalled request returned")
	}
}

func TestChatCompletionsReplies(t *testing.T) {
	s := providertest.New(t)
	s.SetChatReply("Hello, world.")
	resp, err := http.Post(s.URL+"/v1/chat/completions", "application/json",
		strings.NewReader(`{"model":"m","messages":[{"role":"user","content":"hello world"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Choices []struct {
			Message struct{ Content string } `json:"message"`
		} `json:"choices"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if len(out.Choices) != 1 || out.Choices[0].Message.Content != "Hello, world." {
		t.Fatalf("reply = %+v", out)
	}
	if r := s.Requests()[0]; !strings.Contains(string(r.Body), "hello world") {
		t.Fatalf("body not recorded: %q", r.Body)
	}
}

// wav returns a 16 kHz mono 16-bit WAV of d.
func wav(d time.Duration) []byte {
	n := int(d.Seconds() * 16000)
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(36+2*n))
	b.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(1), uint32(16000), uint32(32000), uint16(2), uint16(16)} {
		binary.Write(&b, binary.LittleEndian, v)
	}
	b.WriteString("data")
	binary.Write(&b, binary.LittleEndian, uint32(2*n))
	b.Write(make([]byte, 2*n))
	return b.Bytes()
}

func upload(t *testing.T, url string, header http.Header, fields map[string]string, audio []byte) (int, string) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		w.WriteField(k, v)
	}
	f, _ := w.CreateFormFile("file", "audio.wav")
	f.Write(audio)
	w.Close()
	req, _ := http.NewRequest("POST", url, &body)
	req.Header = header
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(b)
}

func TestTranscriptionsRecordTheForm(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("k")
	s.SetTranscript("hello there", "")
	code, body := upload(t, s.URL+"/v1/audio/transcriptions",
		http.Header{"Authorization": {"Bearer k"}}, map[string]string{"model": "whisper-1", "prompt": "Kubernetes"}, wav(time.Second))
	if code != 200 || !strings.Contains(body, `"text":"hello there"`) {
		t.Fatalf("got %d %s", code, body)
	}
	r := s.Requests()[0]
	if r.Form["model"] != "whisper-1" || r.Form["prompt"] != "Kubernetes" || r.AudioDuration != time.Second {
		t.Fatalf("request = %+v", r)
	}
}

func TestSarvamSpeechToTextUsesItsHeaderAndRejectsLongAudio(t *testing.T) {
	s := providertest.New(t)
	s.SetKey("k")
	s.SetTranscript("नमस्ते", "hi-IN")
	s.RejectOver30s(true)
	hdr := http.Header{"Api-Subscription-Key": {"k"}}
	code, body := upload(t, s.URL+"/speech-to-text", hdr, map[string]string{"model": "saaras:v4", "mode": "transcribe"}, wav(2*time.Second))
	if code != 200 || !strings.Contains(body, `"transcript":"नमस्ते"`) || !strings.Contains(body, `"language_code":"hi-IN"`) {
		t.Fatalf("got %d %s", code, body)
	}
	if code, _ := upload(t, s.URL+"/speech-to-text", hdr, nil, wav(31*time.Second)); code != 400 {
		t.Fatalf("31 s audio status = %d, want 400", code)
	}
	if code, _ := upload(t, s.URL+"/speech-to-text", http.Header{"Authorization": {"Bearer k"}}, nil, wav(time.Second)); code != 403 {
		t.Fatalf("bearer auth on Sarvam status = %d, want 403", code)
	}
}

func TestTranscriptionModelList(t *testing.T) {
	s := providertest.New(t)
	s.SetTranscriptionModels("openai/whisper-1")
	resp, body := get(t, s.URL+"/api/v1/audio/transcriptions/models", "")
	if resp.StatusCode != 200 || !strings.Contains(body, `"openai/whisper-1"`) {
		t.Fatalf("got %d %s", resp.StatusCode, body)
	}
}
