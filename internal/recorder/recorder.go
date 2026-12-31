// Package recorder пишет микрофон в 16 кГц моно.
package recorder

import "github.com/egoist/mygo/plugins/audiocapture"

type Recording struct {
	rec    *audiocapture.Recorder
	failed chan struct{}
}

// Start открывает микрофон. push получает куски звука; срез переиспользуется.
func Start(push func([]float32)) (*Recording, error) {
	failed := make(chan struct{})
	rec, err := audiocapture.Open(audiocapture.Options{
		Format:    audiocapture.PresetSpeech,
		HighPass:  true,
		OnSamples: func(s []float32, _ audiocapture.FrameInfo) { push(s) },
		OnError:   func(error) { close(failed) }, // called at most once
	})
	if err != nil {
		return nil, err
	}
	if err := rec.Start(); err != nil {
		_ = rec.Close()
		return nil, err
	}
	return &Recording{rec, failed}, nil
}

// Failed is closed when the microphone stops by itself during the recording.
func (r *Recording) Failed() <-chan struct{} { return r.failed }

// Stop закрывает микрофон; после возврата push больше не вызывается.
// The error says why the microphone stopped before that.
func (r *Recording) Stop() error {
	_ = r.rec.Close() // always nil
	return r.rec.Err()
}

// Level — текущая громкость от 0 (тишина) до 1 (громкая речь).
func (r *Recording) Level() float32 {
	const floor, ceil = -52, -14 // dBFS
	db := r.rec.Level().RMSDB
	return max(0, min(1, (db-floor)/(ceil-floor)))
}
