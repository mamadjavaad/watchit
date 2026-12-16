//go:build windows

package player

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var (
	winmm    = syscall.NewLazyDLL("winmm.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procWaveOutOpen          = winmm.NewProc("waveOutOpen")
	procWaveOutClose         = winmm.NewProc("waveOutClose")
	procWaveOutPrepareHeader = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutUnprepareHdr  = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutWrite         = winmm.NewProc("waveOutWrite")
	procWaveOutPause         = winmm.NewProc("waveOutPause")
	procWaveOutRestart       = winmm.NewProc("waveOutRestart")
	procWaveOutReset         = winmm.NewProc("waveOutReset")
	procWaveOutGetPosition   = winmm.NewProc("waveOutGetPosition")

	procCreateEventW        = kernel32.NewProc("CreateEventW")
	procSetEvent            = kernel32.NewProc("SetEvent")
	procWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle         = kernel32.NewProc("CloseHandle")
)

const (
	waveMapper    = ^uintptr(0)
	callbackEvent = 0x00050000
	whdrDone      = 0x00000001
	whdrPrepared  = 0x00000002
	whdrInQueue   = 0x00000010
	timeSamples   = 0x0002

	pcmSampleRate = 48000
	pcmChannels   = 2
	pcmBits       = 16
	ringCount     = 12
	ringBufBytes  = 7680 // 40ms @ 48kHz stereo 16-bit
)

type waveFormatEx struct {
	wFormatTag      uint16
	nChannels       uint16
	nSamplesPerSec  uint32
	nAvgBytesPerSec uint32
	nBlockAlign     uint16
	wBitsPerSample  uint16
	cbSize          uint16
}

type waveHdr struct {
	lpData          uintptr
	dwBufferLength  uint32
	dwBytesRecorded uint32
	dwUser          uintptr
	dwFlags         uint32
	dwLoops         uint32
	lpNext          uintptr
	reserved        uintptr
}

type mmTime struct {
	wType  uint32
	sample uint32
	pad    uint32
}

type audioSlot struct {
	hdr  waveHdr
	data [ringBufBytes]byte
}

// WaveOut wraps Windows WinMM waveOut with event-driven ring buffers and sample clock tracking.
type WaveOut struct {
	mu     sync.Mutex
	handle uintptr
	event  uintptr
	slots  [ringCount]audioSlot
	next   int
	closed atomic.Bool

	volumeBits atomic.Uint32 // math.Float32bits
	muted      atomic.Bool
}

// NewWaveOut opens the default Windows audio output device at 48kHz stereo 16-bit PCM.
func NewWaveOut() (*WaveOut, error) {
	ev, _, err := procCreateEventW.Call(0, 0, 0, 0)
	if ev == 0 {
		return nil, fmt.Errorf("CreateEventW: %w", err)
	}

	wfx := waveFormatEx{
		wFormatTag:      1, // WAVE_FORMAT_PCM
		nChannels:       pcmChannels,
		nSamplesPerSec:  pcmSampleRate,
		nAvgBytesPerSec: pcmSampleRate * pcmChannels * (pcmBits / 8),
		nBlockAlign:     pcmChannels * (pcmBits / 8),
		wBitsPerSample:  pcmBits,
		cbSize:          0,
	}

	var hWave uintptr
	ret, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&hWave)),
		waveMapper,
		uintptr(unsafe.Pointer(&wfx)),
		ev,
		0,
		callbackEvent,
	)
	if ret != 0 {
		_, _, _ = procCloseHandle.Call(ev)
		return nil, fmt.Errorf("waveOutOpen failed: code %d", ret)
	}

	wo := &WaveOut{
		handle: hWave,
		event:  ev,
	}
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
		// Keep frame alignment (4 bytes per stereo 16-bit sample).
		chunk &^= 3
		if chunk == 0 {
			return nil
		}

		if err := w.writeSlot(pcm[:chunk]); err != nil {
			return err
		}
		pcm = pcm[chunk:]
	}
	return nil
}

func (w *WaveOut) writeSlot(chunk []byte) error {
	for !w.closed.Load() {
		w.mu.Lock()
		if w.handle == 0 || w.closed.Load() {
			w.mu.Unlock()
			return nil
		}
		slot := &w.slots[w.next]
		flags := slot.hdr.dwFlags
		inQueue := (flags & whdrInQueue) != 0
		isDone := (flags & whdrDone) != 0

		if !inQueue || isDone {
			if (flags & whdrPrepared) != 0 {
				_, _, _ = procWaveOutUnprepareHdr.Call(w.handle, uintptr(unsafe.Pointer(&slot.hdr)), unsafe.Sizeof(slot.hdr))
			}
			copy(slot.data[:len(chunk)], chunk)
			w.applyGain(slot.data[:len(chunk)])

			slot.hdr = waveHdr{
				lpData:         uintptr(unsafe.Pointer(&slot.data[0])),
				dwBufferLength: uint32(len(chunk)),
			}
			r1, _, _ := procWaveOutPrepareHeader.Call(w.handle, uintptr(unsafe.Pointer(&slot.hdr)), unsafe.Sizeof(slot.hdr))
			if r1 != 0 {
				w.mu.Unlock()
				return fmt.Errorf("waveOutPrepareHeader: %d", r1)
			}
			r2, _, _ := procWaveOutWrite.Call(w.handle, uintptr(unsafe.Pointer(&slot.hdr)), unsafe.Sizeof(slot.hdr))
			if r2 != 0 {
				_, _, _ = procWaveOutUnprepareHdr.Call(w.handle, uintptr(unsafe.Pointer(&slot.hdr)), unsafe.Sizeof(slot.hdr))
				w.mu.Unlock()
				return fmt.Errorf("waveOutWrite: %d", r2)
			}
			w.next = (w.next + 1) % ringCount
			w.mu.Unlock()
			return nil
		}
		w.mu.Unlock()

		_, _, _ = procWaitForSingleObject.Call(w.event, 40)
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
	defer w.mu.Unlock()
	if w.handle != 0 {
		_, _, _ = procWaveOutPause.Call(w.handle)
	}
}

// Resume resumes audio playback.
func (w *WaveOut) Resume() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.handle != 0 {
		_, _, _ = procWaveOutRestart.Call(w.handle)
	}
}

// Reset flushes queued audio buffers and resets sample position to zero.
func (w *WaveOut) Reset() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.handle != 0 {
		_, _, _ = procWaveOutReset.Call(w.handle)
		for i := range w.slots {
			if (w.slots[i].hdr.dwFlags & whdrPrepared) != 0 {
				_, _, _ = procWaveOutUnprepareHdr.Call(w.handle, uintptr(unsafe.Pointer(&w.slots[i].hdr)), unsafe.Sizeof(w.slots[i].hdr))
			}
			w.slots[i].hdr.dwFlags = 0
		}
		w.next = 0
	}
	if w.event != 0 {
		_, _, _ = procSetEvent.Call(w.event)
	}
}

// PlayedSeconds returns the elapsed audio hardware sample position in seconds.
func (w *WaveOut) PlayedSeconds() float64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.handle == 0 {
		return 0
	}
	mt := mmTime{wType: timeSamples}
	ret, _, _ := procWaveOutGetPosition.Call(w.handle, uintptr(unsafe.Pointer(&mt)), unsafe.Sizeof(mt))
	if ret != 0 || mt.wType != timeSamples {
		return 0
	}
	return float64(mt.sample) / float64(pcmSampleRate)
}

// Close stops audio output and frees all native WinMM resources.
func (w *WaveOut) Close() {
	w.closed.Store(true)
	if w.event != 0 {
		_, _, _ = procSetEvent.Call(w.event)
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.handle != 0 {
		_, _, _ = procWaveOutReset.Call(w.handle)
		for i := range w.slots {
			if (w.slots[i].hdr.dwFlags & whdrPrepared) != 0 {
				_, _, _ = procWaveOutUnprepareHdr.Call(w.handle, uintptr(unsafe.Pointer(&w.slots[i].hdr)), unsafe.Sizeof(w.slots[i].hdr))
			}
			w.slots[i].hdr.dwFlags = 0
		}
		_, _, _ = procWaveOutClose.Call(w.handle)
		w.handle = 0
	}
	if w.event != 0 {
		_, _, _ = procCloseHandle.Call(w.event)
		w.event = 0
	}
}
