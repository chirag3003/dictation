package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"strings"
	"time"

	"github.com/chirag3003/dictation/internal/audio"
	"github.com/chirag3003/dictation/internal/config"
	"github.com/chirag3003/dictation/internal/dictation"
	"github.com/chirag3003/dictation/internal/models"
	"github.com/chirag3003/dictation/internal/paths"
	"github.com/chirag3003/dictation/internal/procstat"
	"github.com/chirag3003/dictation/internal/stt"
)

// cmdListen runs one Dictation through the service, or with --local in this
// process.
func cmdListen(args []string) error {
	fs := flag.NewFlagSet("listen", flag.ContinueOnError)
	local := fs.Bool("local", false, "load the model in this process instead of using the service")
	wav := fs.String("wav", "", "with --local: feed this 16 kHz mono WAV file in real time instead of the mic")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *wav != "" && !*local {
		return errors.New("--wav needs --local")
	}
	if !*local {
		return listenService()
	}
	return listenLocal(*wav)
}

// listenLocal runs one Dictation in this process: it loads the model,
// captures the mic (or plays a WAV file in real time) and prints Live text,
// then the Transcript and timings.
func listenLocal(wav string) error {
	cfg, err := config.Load(paths.ConfigFile())
	if err != nil {
		return err
	}
	m, ok := models.Lookup(cfg.Model)
	if !ok {
		return fmt.Errorf("unknown model %q in config", cfg.Model)
	}
	store := models.Store{Root: paths.ModelsDir()}
	if !store.Installed(m) {
		return fmt.Errorf("model %s is not installed; run: dictation models pull", m.ID)
	}

	rssBefore := procstat.RSS()
	t0 := time.Now()
	engine, err := stt.NewSherpa(stt.SherpaConfig{Name: m.ID, Dir: store.Path(m), NumThreads: cfg.NumThreads})
	if err != nil {
		return err
	}
	defer engine.Close()
	fmt.Fprintf(os.Stderr, "loaded %s in %v (RSS %s → %s)\n", m.ID, time.Since(t0).Round(time.Millisecond), mb(rssBefore), mb(procstat.RSS()))

	d := dictation.Begin(engine, dictation.Options{
		TrailingAudio: cfg.TrailingAudio(),
		OnLiveText:    func(s string) { fmt.Printf("\r\033[K… %s", lastChars(s, 100)) },
	})

	if wav != "" {
		if err := playWAV(wav, d); err != nil {
			d.Cancel()
			return err
		}
	} else {
		mic := &audio.Mic{Device: cfg.Device}
		if err := mic.Open(d.Feed); err != nil {
			d.Cancel()
			return err
		}
		fmt.Fprintln(os.Stderr, "listening; press Enter (or Ctrl+C) to stop")
		waitForStop()
		// The mic keeps feeding during the trailing-audio window.
		defer mic.Close()
	}

	res := d.Stop()
	fmt.Printf("\r\033[K")
	printResult(res)
	fmt.Printf("  resident memory:   %s\n", mb(procstat.RSS()))
	return nil
}

func playWAV(path string, d *dictation.Dictation) error {
	samples, rate, err := audio.ReadWAV(path)
	if err != nil {
		return err
	}
	if rate != stt.SampleRate {
		return fmt.Errorf("%s is %d Hz; need %d Hz", path, rate, stt.SampleRate)
	}
	const period = 20 * time.Millisecond
	n := stt.SampleRate * int(period/time.Millisecond) / 1000
	tick := time.NewTicker(period)
	defer tick.Stop()
	for i := 0; i < len(samples); i += n {
		d.Feed(samples[i:min(i+n, len(samples))])
		<-tick.C
	}
	return nil
}

func waitForStop() {
	done := make(chan struct{}, 2)
	go func() {
		bufio.NewReader(os.Stdin).ReadString('\n')
		done <- struct{}{}
	}()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)
	select {
	case <-done:
	case <-sig:
	}
}

func printResult(res dictation.Result) {
	fmt.Printf("%s\n\n", res.Transcript)
	t := res.Timings
	fmt.Printf("  model:             %s\n", res.Model)
	fmt.Printf("  audio:             %v\n", res.Audio.Round(time.Millisecond))
	fmt.Printf("  release-to-text:   %v\n", ms(t.ReleaseToText))
	fmt.Printf("  final-chunk decode:%v\n", " "+ms(t.FinalDecode))
	if len(t.ChunkDecodes) > 0 {
		fmt.Printf("  per-chunk decode:  %s\n", chunkStats(t.ChunkDecodes))
	}
}

// chunkStats summarizes the decode time of each audio buffer that completed
// at least one model chunk (most buffers only queue audio and take ~0 ms).
func chunkStats(ds []time.Duration) string {
	var work []time.Duration
	for _, d := range ds {
		if d >= time.Millisecond {
			work = append(work, d)
		}
	}
	if len(work) == 0 {
		return fmt.Sprintf("%d buffers, all < 1 ms", len(ds))
	}
	slices.Sort(work)
	var sum time.Duration
	for _, d := range work {
		sum += d
	}
	return fmt.Sprintf("%d chunks, mean %s, p50 %s, max %s", len(work),
		ms(sum/time.Duration(len(work))), ms(work[len(work)/2]), ms(work[len(work)-1]))
}

func ms(d time.Duration) string { return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond)) }
func mb(b int64) string         { return fmt.Sprintf("%.0f MB", float64(b)/(1<<20)) }

func lastChars(s string, n int) string {
	r := []rune(strings.ReplaceAll(s, "\n", " "))
	if len(r) <= n {
		return string(r)
	}
	return string(r[len(r)-n:])
}
