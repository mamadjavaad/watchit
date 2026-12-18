//go:build darwin

package player

/*
#cgo LDFLAGS: -framework AudioToolbox -framework CoreFoundation
#include <AudioToolbox/AudioToolbox.h>
#include <pthread.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <sys/time.h>

#define WI_AQ_RING_COUNT 12
#define WI_AQ_BUF_BYTES  7680
#define WI_AQ_SAMPLE_RATE 48000.0

typedef struct {
	AudioQueueRef queue;
	AudioQueueBufferRef bufs[WI_AQ_RING_COUNT];
	int inUse[WI_AQ_RING_COUNT];
	int next;
	int started;
	int paused;
	int closed;
	int resetting;
	pthread_mutex_t mu;
	pthread_cond_t  cond;
} wi_aq_ctx;

static void wiAQCallback(void* userData, AudioQueueRef aq, AudioQueueBufferRef buf) {
	(void)aq;
	wi_aq_ctx* ctx = (wi_aq_ctx*)userData;
	if (!ctx) return;
	int idx = (int)(intptr_t)buf->mUserData;
	pthread_mutex_lock(&ctx->mu);
	if (idx >= 0 && idx < WI_AQ_RING_COUNT) {
		ctx->inUse[idx] = 0;
	}
	pthread_cond_signal(&ctx->cond);
	pthread_mutex_unlock(&ctx->mu);
}

static wi_aq_ctx* wi_aq_open(OSStatus* outErr) {
	wi_aq_ctx* ctx = (wi_aq_ctx*)calloc(1, sizeof(wi_aq_ctx));
	if (!ctx) {
		if (outErr) *outErr = -108;
		return NULL;
	}
	pthread_mutex_init(&ctx->mu, NULL);
	pthread_cond_init(&ctx->cond, NULL);

	AudioStreamBasicDescription fmt;
	memset(&fmt, 0, sizeof(fmt));
	fmt.mSampleRate       = WI_AQ_SAMPLE_RATE;
	fmt.mFormatID         = kAudioFormatLinearPCM;
	fmt.mFormatFlags      = kAudioFormatFlagIsSignedInteger | kAudioFormatFlagIsPacked;
	fmt.mBytesPerPacket   = 4;
	fmt.mFramesPerPacket  = 1;
	fmt.mBytesPerFrame    = 4;
	fmt.mChannelsPerFrame = 2;
	fmt.mBitsPerChannel   = 16;

	OSStatus st = AudioQueueNewOutput(&fmt, wiAQCallback, ctx, NULL, NULL, 0, &ctx->queue);
	if (st != noErr || !ctx->queue) {
		pthread_cond_destroy(&ctx->cond);
		pthread_mutex_destroy(&ctx->mu);
		free(ctx);
		if (outErr) *outErr = st;
		return NULL;
	}
	for (int i = 0; i < WI_AQ_RING_COUNT; i++) {
		st = AudioQueueAllocateBuffer(ctx->queue, WI_AQ_BUF_BYTES, &ctx->bufs[i]);
		if (st != noErr || !ctx->bufs[i]) {
			AudioQueueDispose(ctx->queue, true);
			pthread_cond_destroy(&ctx->cond);
			pthread_mutex_destroy(&ctx->mu);
			free(ctx);
			if (outErr) *outErr = st;
			return NULL;
		}
		ctx->bufs[i]->mUserData = (void*)(intptr_t)i;
	}
	if (outErr) *outErr = noErr;
	return ctx;
}

static int wi_aq_write_slot(wi_aq_ctx* ctx, const void* pcm, int len, OSStatus* outErr) {
	if (!ctx || len <= 0 || len > WI_AQ_BUF_BYTES) return 0;

	pthread_mutex_lock(&ctx->mu);
	while (!ctx->closed) {
		if (!ctx->resetting && !ctx->inUse[ctx->next]) {
			int idx = ctx->next;
			AudioQueueBufferRef buf = ctx->bufs[idx];
			memcpy(buf->mAudioData, pcm, (size_t)len);
			buf->mAudioDataByteSize = (UInt32)len;
			ctx->inUse[idx] = 1;
			ctx->next = (idx + 1) % WI_AQ_RING_COUNT;
			int needStart = (!ctx->started && !ctx->paused);
			pthread_mutex_unlock(&ctx->mu);

			OSStatus st = AudioQueueEnqueueBuffer(ctx->queue, buf, 0, NULL);
			if (st != noErr) {
				pthread_mutex_lock(&ctx->mu);
				ctx->inUse[idx] = 0;
				pthread_cond_signal(&ctx->cond);
				pthread_mutex_unlock(&ctx->mu);
				if (outErr) *outErr = st;
				return -1;
			}
			if (needStart) {
				st = AudioQueueStart(ctx->queue, NULL);
				if (st == noErr) {
					pthread_mutex_lock(&ctx->mu);
					ctx->started = 1;
					pthread_mutex_unlock(&ctx->mu);
				}
			}
			if (outErr) *outErr = noErr;
			return 0;
		}

		struct timeval tv;
		struct timespec ts;
		gettimeofday(&tv, NULL);
		ts.tv_sec = tv.tv_sec;
		ts.tv_nsec = (tv.tv_usec + 40000L) * 1000L;
		if (ts.tv_nsec >= 1000000000L) {
			ts.tv_sec += ts.tv_nsec / 1000000000L;
			ts.tv_nsec %= 1000000000L;
		}
		pthread_cond_timedwait(&ctx->cond, &ctx->mu, &ts);
	}
	pthread_mutex_unlock(&ctx->mu);
	return 0;
}

static void wi_aq_pause(wi_aq_ctx* ctx) {
	if (!ctx) return;
	pthread_mutex_lock(&ctx->mu);
	ctx->paused = 1;
	AudioQueueRef q = ctx->queue;
	int closed = ctx->closed;
	pthread_mutex_unlock(&ctx->mu);
	if (!closed && q) {
		AudioQueuePause(q);
	}
}

static void wi_aq_resume(wi_aq_ctx* ctx) {
	if (!ctx) return;
	pthread_mutex_lock(&ctx->mu);
	ctx->paused = 0;
	AudioQueueRef q = ctx->queue;
	int closed = ctx->closed;
	pthread_mutex_unlock(&ctx->mu);
	if (!closed && q) {
		OSStatus st = AudioQueueStart(q, NULL);
		if (st == noErr) {
			pthread_mutex_lock(&ctx->mu);
			ctx->started = 1;
			pthread_mutex_unlock(&ctx->mu);
		}
	}
}

static void wi_aq_reset(wi_aq_ctx* ctx) {
	if (!ctx) return;
	pthread_mutex_lock(&ctx->mu);
	if (ctx->closed || !ctx->queue) {
		pthread_mutex_unlock(&ctx->mu);
		return;
	}
	ctx->resetting = 1;
	ctx->started = 0;
	AudioQueueRef q = ctx->queue;
	pthread_mutex_unlock(&ctx->mu);

	AudioQueueReset(q);

	pthread_mutex_lock(&ctx->mu);
	for (int i = 0; i < WI_AQ_RING_COUNT; i++) {
		ctx->inUse[i] = 0;
	}
	ctx->next = 0;
	ctx->resetting = 0;
	pthread_cond_broadcast(&ctx->cond);
	pthread_mutex_unlock(&ctx->mu);
}

static double wi_aq_played_seconds(wi_aq_ctx* ctx) {
	if (!ctx) return 0.0;
	pthread_mutex_lock(&ctx->mu);
	AudioQueueRef q = ctx->queue;
	int closed = ctx->closed;
	pthread_mutex_unlock(&ctx->mu);
	if (closed || !q) return 0.0;

	AudioTimeStamp ts;
	memset(&ts, 0, sizeof(ts));
	OSStatus st = AudioQueueGetCurrentTime(q, NULL, &ts, NULL);
	if (st != noErr || (ts.mFlags & kAudioTimeStampSampleTimeValid) == 0 || ts.mSampleTime < 0) {
		return 0.0;
	}
	return ts.mSampleTime / WI_AQ_SAMPLE_RATE;
}

static void wi_aq_close(wi_aq_ctx* ctx) {
	if (!ctx) return;
	pthread_mutex_lock(&ctx->mu);
	if (ctx->closed) {
		pthread_mutex_unlock(&ctx->mu);
		return;
	}
	ctx->closed = 1;
	AudioQueueRef q = ctx->queue;
	pthread_cond_broadcast(&ctx->cond);
	pthread_mutex_unlock(&ctx->mu);

	if (q) {
		AudioQueueStop(q, true);
		AudioQueueDispose(q, true);
	}
	pthread_cond_destroy(&ctx->cond);
	pthread_mutex_destroy(&ctx->mu);
	free(ctx);
}
*/
import "C"

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"
)

const (
	pcmSampleRate = 48000
	pcmChannels   = 2
	pcmBits       = 16
	ringBufBytes  = 7680
)

// WaveOut wraps macOS CoreAudio AudioQueue with ring buffers and sample clock tracking.
type WaveOut struct {
	mu         sync.Mutex
	ctx        *C.wi_aq_ctx
	scratch    [ringBufBytes]byte
	closed     atomic.Bool
	volumeBits atomic.Uint32
	muted      atomic.Bool
}

// NewWaveOut opens the default macOS audio output device at 48kHz stereo 16-bit PCM.
func NewWaveOut() (*WaveOut, error) {
	var osErr C.OSStatus
	ctx := C.wi_aq_open(&osErr)
	if ctx == nil {
		return nil, fmt.Errorf("AudioQueueNewOutput failed: OSStatus %d", int(osErr))
	}
	wo := &WaveOut{ctx: ctx}
	wo.SetVolume(1.0)
	return wo, nil
}

// SetVolume sets output gain in [0, 1].
func (w *WaveOut) SetVolume(v float32) {
	if v < 0 {
		v = 0
	} else if v > 1 {
		v = 1
	}
	w.volumeBits.Store(*(*uint32)(unsafe.Pointer(&v)))
}

// SetMuted toggles mute state without discarding queued buffers.
func (w *WaveOut) SetMuted(m bool) {
	w.muted.Store(m)
}

// Write queues PCM s16le 48kHz stereo samples, waiting for free ring slots as needed.
func (w *WaveOut) Write(pcm []byte) error {
	for len(pcm) > 0 && !w.closed.Load() {
		chunk := len(pcm)
		if chunk > ringBufBytes {
			chunk = ringBufBytes
		}
		chunk &^= 3
		if chunk == 0 {
			return nil
		}

		copy(w.scratch[:chunk], pcm[:chunk])
		w.applyGain(w.scratch[:chunk])

		w.mu.Lock()
		ctx := w.ctx
		w.mu.Unlock()
		if ctx == nil || w.closed.Load() {
			return nil
		}

		var osErr C.OSStatus
		if C.wi_aq_write_slot(ctx, unsafe.Pointer(&w.scratch[0]), C.int(chunk), &osErr) != 0 {
			return fmt.Errorf("AudioQueueEnqueueBuffer failed: OSStatus %d", int(osErr))
		}
		pcm = pcm[chunk:]
	}
	return nil
}

func (w *WaveOut) applyGain(buf []byte) {
	if w.muted.Load() {
		clear(buf)
		return
	}
	bits := w.volumeBits.Load()
	vol := *(*float32)(unsafe.Pointer(&bits))
	if vol >= 0.999 {
		return
	}
	if vol <= 0.001 {
		clear(buf)
		return
	}
	scale := int32(vol * 32768)
	for i := 0; i+1 < len(buf); i += 2 {
		s := int16(uint16(buf[i]) | uint16(buf[i+1])<<8)
		scaled := (int32(s) * scale) >> 15
		if scaled > 32767 {
			scaled = 32767
		} else if scaled < -32768 {
			scaled = -32768
		}
		u := uint16(int16(scaled))
		buf[i] = byte(u)
		buf[i+1] = byte(u >> 8)
	}
}

// Pause pauses audio playback immediately.
func (w *WaveOut) Pause() {
	w.mu.Lock()
	ctx := w.ctx
	w.mu.Unlock()
	if ctx != nil {
		C.wi_aq_pause(ctx)
	}
}

// Resume resumes audio playback.
func (w *WaveOut) Resume() {
	w.mu.Lock()
	ctx := w.ctx
	w.mu.Unlock()
	if ctx != nil {
		C.wi_aq_resume(ctx)
	}
}

// Reset flushes queued audio buffers and resets sample position to zero.
func (w *WaveOut) Reset() {
	w.mu.Lock()
	ctx := w.ctx
	w.mu.Unlock()
	if ctx != nil {
		C.wi_aq_reset(ctx)
	}
}

// PlayedSeconds returns the elapsed audio hardware sample position in seconds.
func (w *WaveOut) PlayedSeconds() float64 {
	w.mu.Lock()
	ctx := w.ctx
	w.mu.Unlock()
	if ctx == nil {
		return 0
	}
	return float64(C.wi_aq_played_seconds(ctx))
}

// Close stops audio output and frees all CoreAudio resources.
func (w *WaveOut) Close() {
	if !w.closed.CompareAndSwap(false, true) {
		return
	}
	w.mu.Lock()
	ctx := w.ctx
	w.ctx = nil
	w.mu.Unlock()
	if ctx != nil {
		C.wi_aq_close(ctx)
	}
}
