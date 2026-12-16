package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

var errToolRegistration = errors.New("The X-E5 didn’t finish connecting. Keep it awake, close other camera apps and try again.")

// A job owns the Bluetooth connection from discovery through cleanup. The
// browser only sees the metadata and progress, never raw camera settings.
type settingsStatus struct {
	Stats                                       bool
	Report                                      *cameraReport `json:",omitempty"`
	Busy, Confirm, Writing, Failed              bool
	Stopped                                     bool `json:",omitempty"`
	Completed                                   bool `json:",omitempty"`
	Stage, Message, Firmware, Log, Ticket, Name string
	Bytes, Total                                int
}
type settingsJob struct {
	stats, canReadLens bool
	cameraID           string // CoreBluetooth peripheral identifier, never logged
	extraReads         []string
	wire               settingsWire
	ops                chan fileEvent
	ready              chan string
	confirm            chan bool
	started            time.Time
}

var config struct {
	sync.Mutex
	job        *settingsJob
	status     settingsStatus
	lastReport *cameraReport
}

func configActive() bool           { config.Lock(); defer config.Unlock(); return config.job != nil }
func configStatus() settingsStatus { config.Lock(); defer config.Unlock(); return config.status }
func (j *settingsJob) log(s string) {
	if diagnosticsOff.Load() {
		return
	}
	config.Lock()
	defer config.Unlock()
	if config.job == j && len(config.status.Log) < 8192 {
		config.status.Log += fmt.Sprintf("%6.2fs  %s\n", time.Since(j.started).Seconds(), s)
	}
}
func (j *settingsJob) progress(n, total int) {
	config.Lock()
	defer config.Unlock()
	if config.job == j {
		config.status.Bytes = n
		config.status.Total = total
	}
}
func (j *settingsJob) stage(stage, msg string) {
	config.Lock()
	defer config.Unlock()
	if j == config.job {
		config.status.Stage = stage
		config.status.Message = msg
		config.status.Bytes = 0
		config.status.Total = 0
	}
}
func (j *settingsJob) fail(err error) {
	select {
	case j.wire.events <- fileEvent{err: err}:
	default:
	}
}
func newJob() *settingsJob {
	j := &settingsJob{started: time.Now(), ready: make(chan string, 1), ops: make(chan fileEvent, 1), confirm: make(chan bool, 1)}
	j.wire = settingsWire{events: make(chan fileEvent, 12), lost: make(chan struct{}), timeout: 22 * time.Second, progress: j.progress, trace: j.log, send: func(e fileEvent) {
		j.ops <- e
		bluetooth("settingsIO")
	}}
	return j
}
func settingsAction(q request) (any, error) {
	if q.Action == "backupStatus" {
		return configStatus(), nil
	}
	if q.Action == "backupStop" {
		config.Lock()
		defer config.Unlock()
		if j := config.job; j != nil && j.stats && j.wire.stop != nil {
			if config.status.Stage == "Finishing camera stats" {
				return false, nil
			}
			select {
			case <-j.wire.stop:
			default:
				close(j.wire.stop)
			}
			return true, nil
		}
		if config.job == nil || config.status.Stage != "Connecting" {
			return false, nil
		}
		config.job.fail(errors.New("Connection stopped"))
		return true, nil
	}
	if q.Action == "backupConfirm" || q.Action == "backupCancel" {
		config.Lock()
		defer config.Unlock()
		if config.job == nil || !config.status.Confirm || q.Ticket != config.status.Ticket || q.Ticket == "" {
			return nil, errors.New("restore confirmation expired")
		}
		config.status.Confirm = false
		config.job.confirm <- q.Action == "backupConfirm"
		return true, nil
	}
	// Reading the local library should never wait on a camera download.
	// Backups are published by atomic rename.
	if q.Action == "backupList" {
		return listBackups()
	}
	if q.Action == "backupFolder" {
		if err := os.MkdirAll(settingsDir(), 0700); err != nil {
			return nil, err
		}
		return true, exec.Command("/usr/bin/open", settingsDir()).Run()
	}
	lock.Lock()
	defer lock.Unlock()
	if configActive() {
		return nil, errors.New("a camera settings transfer is in progress")
	}
	var target savedSettings
	var err error
	if q.Action != "backupCreate" && q.Action != "cameraStats" {
		if target, err = loadBackup(q.ID); err != nil {
			return nil, err
		}
	}
	switch q.Action {
	case "cameraStats":
		q.Name = "Camera stats"
	case "backupRename":
		if target.Name, err = backupName(q.Name); err != nil {
			return nil, err
		}
		return true, storeBackup(target)
	case "backupDelete":
		return true, os.Remove(filepath.Join(settingsDir(), target.ID+".fpbackup"))
	case "backupCreate":
		if q.Name, err = backupName(q.Name); err != nil {
			return nil, err
		}
	case "backupPrepare":
		if target.summary().Unverified != "" {
			return nil, errors.New("cannot restore an unverified copy")
		}
		q.Name = target.Name
	default:
		return nil, errors.New("unknown backup action")
	}
	radioLock.Lock()
	occupied := status.Join.Busy || status.Network != "" || status.Link == "Bluetooth connected"
	radioLock.Unlock()
	if cam != nil || occupied {
		return nil, errors.New("disconnect the photo session first")
	}
	j := newJob()
	j.stats = q.Action == "cameraStats"
	if j.stats && (runtime.GOOS == "android" || runtime.GOOS == "darwin") {
		j.wire.stop = make(chan struct{})
	}
	config.Lock()
	config.job = j
	config.status = settingsStatus{Stats: j.stats, Busy: true, Stage: "Connecting", Message: "Looking for your X-E5… Confirm only matching pairing codes.", Name: q.Name}
	config.Unlock()
	go j.run(q.Name, target)
	return true, nil
}
func (j *settingsJob) run(name string, target savedSettings) {
	bluetooth("settingsConnect")
	msg, err := j.transfer(name, target)
	// Registration precedes firmware checks, requests and all file operations.
	// Share one retry budget with stats readiness. Never replay a transfer.
	registration := errors.Is(err, errToolRegistration)
	readiness := j.stats && target.ID == "" && errors.Is(err, errStatsNotReady)
	if (registration || readiness) && !j.wire.active && j.cameraID != "" {
		bluetooth("settingsEnd")
		// New channels isolate delayed CoreBluetooth callbacks from the old link.
		next := newJob()
		next.stats, next.cameraID, next.started = j.stats, j.cameraID, j.started
		next.wire.reconnected = true
		next.wire.stop = j.wire.stop
		config.Lock()
		config.job = next
		config.Unlock()
		j = next
		if registration {
			j.log("Registration interrupted · reconnecting to the same X-E5 once")
		} else {
			j.log("Stats unavailable before transfer · reconnecting to the same X-E5 once")
		}
		j.stage("Connecting", "Reconnecting to the same X-E5 with full Bluetooth setup…")
		select {
		case <-j.wire.stop:
			err = errStatsStopped
		case event := <-j.wire.events:
			err = event.err
			if err == nil {
				err = errors.New("unexpected event before reconnection")
			}
		case <-time.After(time.Second):
			bluetooth("settingsConnect")
			msg, err = j.transfer(name, target)
			if errors.Is(err, errStatsNotReady) {
				err = errors.New("Frameport couldn’t start the stats transfer after reconnecting. Keep the camera awake, close XApp and try again.")
			}
		}
	}
	if errors.Is(err, errStatsStopped) {
		j.wire.stopCleanup = true
	}
	if err != nil {
		msg = err.Error()
		s := configStatus()
		if j.wire.active {
			// End a rejected or interrupted transaction. Never retry a restore write.
			j.wire.timeout = 2 * time.Second
			if j.wire.write(fileResult, shortValue(2)) == nil {
				j.log("Cancel acknowledged")
			}
		}
		if s.Writing {
			msg += ". Restore could not be confirmed. Check the camera before trying again. Your safety backup is on this Mac."
		} else if target.ID != "" {
			msg += ". No replacement settings were sent."
		}
	}
	j.log(msg)
	bluetooth("settingsEnd")
	config.Lock()
	config.status.Busy = false
	config.status.Confirm = false
	// Canceling or letting confirmation expire also returns nil, but no restore was written.
	config.status.Completed = !j.stats && err == nil && (target.ID == "" || config.status.Writing)
	config.status.Writing = false
	config.status.Ticket = ""
	config.status.Failed = err != nil && !errors.Is(err, errStatsStopped)
	config.status.Stopped = errors.Is(err, errStatsStopped)
	config.status.Stage = ""
	config.status.Message = msg
	config.status.Name = ""
	config.job = nil
	config.Unlock()
}
func (j *settingsJob) transfer(name string, target savedSettings) (string, error) {
	var fw string
	select {
	case <-j.wire.stop:
		return "", errStatsStopped
	case fw = <-j.ready:
	case e := <-j.wire.events:
		if e.err == nil {
			return "", errors.New("unexpected Bluetooth event")
		}
		return "", e.err
	case <-j.wire.lost:
		return "", errors.New("Bluetooth disconnected")
	case <-time.After(90 * time.Second):
		return "", errors.New("X-E5 connection timed out. Check Bluetooth and pairing")
	}
	config.Lock()
	config.status.Firmware = fw
	config.Unlock()
	restoring := target.ID != ""
	if restoring && fw != target.Firmware {
		return "", errors.New("camera firmware does not match the backup")
	}
	if len(j.wire.setup) != 0 {
		j.stage("Connecting", "Registering Bluetooth notifications with the X-E5…")
		if err := j.wire.prepare(); err != nil {
			return "", err
		}
	}
	if j.stats {
		return j.readStats(fw)
	}
	if restoring {
		name = "Before restore · " + time.Now().Format("2006-01-02 15.04.05")
		j.stage("Saving current settings", "Creating a safety backup before you confirm the restore.")
	} else {
		j.stage("Reading settings", "Keep the X-E5 awake and close to your Mac.")
	}
	w := &j.wire
	data, err := w.receive()
	var issue *backupInfoError
	if err != nil && !errors.As(err, &issue) {
		return "", err
	}
	if issue != nil {
		j.log("File details unverified · " + issue.reason)
	}
	if err = saveSettingsCopy(name, fw, data, issue); err != nil {
		return "", fmt.Errorf("cannot save settings on this Mac · %w", err)
	}
	j.log(fmt.Sprintf("Local copy saved and SHA-256 checked · %d B", len(data)))
	if issue != nil {
		// An ambiguous safety copy must never unlock restore.
		return "", fmt.Errorf("%s. Saved an unverified copy. Restore is disabled for this copy.", issue.reason)
	}
	if err = w.finish(); err != nil {
		return "", fmt.Errorf("backup saved but camera completion is unconfirmed · %w", err)
	}
	if !restoring {
		return "Backup verified and saved on this Mac.", nil
	}
	// End the backup subscription before starting a separate restore request.
	for _, key := range []string{backupState, fileState} {
		if _, err = w.do("unsubscribe", key, nil); err != nil {
			return "", err
		}
	}
	for _, e := range w.pending {
		if e.key != fileState || len(e.data) < 4 || (u16(e.data) != 4 && u16(e.data) != 5) {
			return "", errors.New("unexpected backup completion status")
		}
	}
	w.pending = nil
	j.stage("Restore settings?", "Safety backup saved. This will replace settings on the connected X‑E5 (firmware "+fw+").")
	config.Lock()
	config.status.Confirm = true
	config.status.Ticket = rand.Text()
	config.Unlock()
	select {
	case ok := <-j.confirm:
		if !ok {
			return "Restore canceled. Your safety backup was saved.", nil
		}
	case <-w.lost:
		return "", errors.New("Bluetooth disconnected")
	case <-time.After(2 * time.Minute):
		return "Confirmation expired. No settings were changed.", nil
	}
	config.Lock()
	config.status.Confirm = false
	config.status.Writing = true
	config.status.Ticket = ""
	config.Unlock()
	j.stage("Restoring settings", "Keep the camera on and Frameport open until the transfer finishes.")
	if err = w.transmit(target.Data); err != nil {
		return "", err
	}
	return "Restore transfer acknowledged. Check the settings on your X-E5.", nil
}
