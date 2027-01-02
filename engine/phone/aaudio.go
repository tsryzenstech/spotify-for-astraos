//go:build android

// Sound on a phone with astraOS, by AAudio. Laid beside the other outputs of go-librespot (GNU GPL 3).
package output

/*
#cgo LDFLAGS: -laaudio
#include <aaudio/AAudio.h>
#include <time.h>

static aaudio_result_t astra_open(int rate, int channels, AAudioStream **out) {
	AAudioStreamBuilder *b = 0;
	aaudio_result_t r = AAudio_createStreamBuilder(&b);
	if (r != AAUDIO_OK) return r;
	AAudioStreamBuilder_setDirection(b, AAUDIO_DIRECTION_OUTPUT);
	AAudioStreamBuilder_setSharingMode(b, AAUDIO_SHARING_MODE_SHARED);
	AAudioStreamBuilder_setSampleRate(b, rate);
	AAudioStreamBuilder_setChannelCount(b, channels);
	AAudioStreamBuilder_setFormat(b, AAUDIO_FORMAT_PCM_FLOAT);
	AAudioStreamBuilder_setPerformanceMode(b, AAUDIO_PERFORMANCE_MODE_POWER_SAVING);
	AAudioStreamBuilder_setUsage(b, AAUDIO_USAGE_MEDIA);
	AAudioStreamBuilder_setContentType(b, AAUDIO_CONTENT_TYPE_MUSIC);
	AAudioStreamBuilder_setBufferCapacityInFrames(b, rate / 2);
	r = AAudioStreamBuilder_openStream(b, out);
	AAudioStreamBuilder_delete(b);
	if (r == AAUDIO_OK) AAudioStream_setBufferSizeInFrames(*out, AAudioStream_getBufferCapacityInFrames(*out));
	return r;
}

// Pauses, and waits a moment until it is so: only then may what is left be thrown away.
static void astra_pause(AAudioStream *s, int flush) {
	aaudio_stream_state_t next = AAUDIO_STREAM_STATE_UNINITIALIZED;
	if (AAudioStream_requestPause(s) != AAUDIO_OK) return;
	AAudioStream_waitForStateChange(s, AAUDIO_STREAM_STATE_PAUSING, &next, 200000000LL);
	if (flush && AAudioStream_requestFlush(s) == AAUDIO_OK) AAudioStream_waitForStateChange(s, AAUDIO_STREAM_STATE_FLUSHING, &next, 200000000LL);
}

// How many frames are still to be heard.
static int64_t astra_left(AAudioStream *s, int rate) {
	int64_t wrote = AAudioStream_getFramesWritten(s), at = 0, when = 0;
	if (AAudioStream_getTimestamp(s, CLOCK_MONOTONIC, &at, &when) == AAUDIO_OK) {
		struct timespec t;
		clock_gettime(CLOCK_MONOTONIC, &t);
		int64_t left = wrote - at - ((int64_t) t.tv_sec * 1000000000LL + t.tv_nsec - when) * rate / 1000000000LL;
		return left > 0 ? left : 0;
	}
	int64_t left = wrote - AAudioStream_getFramesRead(s);
	return left > 0 ? left : 0;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
	"unsafe"

	librespot "github.com/devgianlu/go-librespot"
)

type aaudioOutput struct {
	log            librespot.Logger
	reader         librespot.Float32Reader
	rate, channels int

	lock   sync.Mutex
	cond   *sync.Cond
	stream *C.AAudioStream

	running bool // the stream has been started
	paused  bool
	closed  bool
	turn    int // counts what was asked for, so that a late pause knows it is late

	volume       float32
	volumeUpdate chan float32
	err          chan error
}

func newAAudioOutput(opts *NewOutputOptions) (*aaudioOutput, error) {
	out := &aaudioOutput{log: opts.Log, reader: opts.Reader, rate: opts.SampleRate, channels: opts.ChannelCount,
		volume: opts.InitialVolume, volumeUpdate: opts.VolumeUpdate, err: make(chan error, 2)}
	out.cond = sync.NewCond(&out.lock)
	if err := out.open(); err != nil {
		return nil, err
	}
	go out.loop()
	return out, nil
}

func (out *aaudioOutput) open() error {
	out.stream, out.running = nil, false
	if r := C.astra_open(C.int(out.rate), C.int(out.channels), &out.stream); r != C.AAUDIO_OK {
		out.stream = nil
		return fmt.Errorf("the sound cannot be opened: %s", C.GoString(C.AAudio_convertResultToText(r)))
	}
	return nil
}

// write hands over frames until all are taken. Another way out (headphones, a speaker) ends a stream: then there is a
// new one, and the music goes on.
func (out *aaudioOutput) write(floats []float32) error {
	for tries := 0; len(floats) > 0 && !out.closed && !out.paused; {
		if out.stream == nil {
			if err := out.open(); err != nil {
				if tries++; tries > 20 {
					return err
				}
				out.lock.Unlock()
				time.Sleep(100 * time.Millisecond)
				out.lock.Lock()
				continue
			}
		}
		if !out.running {
			if r := C.AAudioStream_requestStart(out.stream); r != C.AAUDIO_OK {
				C.AAudioStream_close(out.stream)
				out.stream = nil
				if tries++; tries > 20 {
					return fmt.Errorf("the sound does not start: %s", C.GoString(C.AAudio_convertResultToText(r)))
				}
				continue
			}
			out.running = true
		}
		n := C.AAudioStream_write(out.stream, unsafe.Pointer(&floats[0]), C.int32_t(len(floats)/out.channels), 60000000)
		if n < 0 {
			out.log.Debugf("sound: %s", C.GoString(C.AAudio_convertResultToText(C.aaudio_result_t(n))))
			C.AAudioStream_close(out.stream)
			out.stream, out.running = nil, false
			if tries++; tries > 20 {
				return fmt.Errorf("the sound stopped")
			}
			continue
		}
		floats = floats[int(n)*out.channels:]
		if len(floats) > 0 { // (it is full: whoever wants to pause may do so now)
			out.lock.Unlock()
			time.Sleep(5 * time.Millisecond)
			out.lock.Lock()
		}
	}
	return nil
}

func (out *aaudioOutput) loop() {
	floats := make([]float32, 2048)
	for {
		out.lock.Lock()
		for out.paused && !out.closed {
			out.cond.Wait()
		}
		if out.closed {
			out.lock.Unlock()
			return
		}
		n, err := out.reader.Read(floats)
		volume := out.volume * out.volume
		for i := 0; i < n; i++ {
			floats[i] *= volume
		}
		if n -= n % out.channels; n > 0 {
			if werr := out.write(floats[:n]); werr != nil {
				err = werr
			}
		}
		if errors.Is(err, io.EOF) {
			// The end: what is still in the stream is heard, then it rests.
			out.paused = true
			out.turn++
			turn := out.turn
			time.AfterFunc(1200*time.Millisecond, func() {
				out.lock.Lock()
				defer out.lock.Unlock()
				if out.turn == turn && out.paused && out.running && out.stream != nil {
					C.astra_pause(out.stream, 0)
					out.running = false
				}
			})
		} else if err != nil {
			out.err <- err
			out.lock.Unlock()
			_ = out.Close()
			return
		}
		out.lock.Unlock()
	}
}

func (out *aaudioOutput) Pause() error {
	out.lock.Lock()
	defer out.lock.Unlock()
	if out.closed || out.paused && !out.running {
		return nil
	}
	out.paused = true
	out.turn++
	if out.stream != nil && out.running {
		C.astra_pause(out.stream, 0)
		out.running = false
	}
	return nil
}

func (out *aaudioOutput) Resume() error {
	out.lock.Lock()
	defer out.lock.Unlock()
	if out.closed {
		return nil
	}
	out.paused = false
	out.turn++
	out.cond.Signal()
	return nil
}

func (out *aaudioOutput) Drop() error {
	out.lock.Lock()
	defer out.lock.Unlock()
	if out.closed || out.stream == nil {
		return nil
	}
	C.astra_pause(out.stream, 1)
	out.running = false
	return nil
}

func (out *aaudioOutput) DelayMs() (int64, error) {
	out.lock.Lock()
	defer out.lock.Unlock()
	if out.closed || out.stream == nil || !out.running {
		return 0, nil
	}
	return int64(C.astra_left(out.stream, C.int(out.rate))) * 1000 / int64(out.rate), nil
}

func (out *aaudioOutput) SetVolume(vol float32) {
	if vol < 0 || vol > 1 {
		panic(fmt.Sprintf("invalid volume value: %0.2f", vol))
	}
	out.volume = vol
	sendVolumeUpdate(out.volumeUpdate, vol)
}

func (out *aaudioOutput) Error() <-chan error { return out.err }

func (out *aaudioOutput) Close() error {
	out.lock.Lock()
	defer out.lock.Unlock()
	if out.closed {
		return nil
	}
	out.closed = true
	if out.stream != nil {
		C.AAudioStream_requestStop(out.stream)
		C.AAudioStream_close(out.stream)
		out.stream = nil
	}
	out.cond.Signal()
	return nil
}
