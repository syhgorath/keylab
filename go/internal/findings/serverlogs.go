package findings

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Sunucu logları özeti (linux-hardening `logs` eylemi; şema: o paketin docs/sunucu-loglari-sema.md). Dosya sunucudan gelir ve GÜVENİLMEZ:
// bilinmeyen tür ve bozuk sayı atlanır, denetim karakterleri boşluğa çevrilir, alanlar kesilir.

const (
	LogsFile   = "sunucu-loglari.tsv"
	logsHeader = "son\tilk\ttur\tsayi\tozne\tkaynak\tayrinti"
	maxLogRows = 2500
)

var (
	logKinds = []string{"giris", "red", "sudo", "sudo_red", "hesap", "engel", "duvar", "hata", "birim"}
	numRe    = regexp.MustCompile(`^[0-9]{1,11}$`)
)

// ErrLogHeader: başlık satırı beklenen şema değil (paket daha yeni ya da dosya bozuk).
var ErrLogHeader = errors.New("log özeti başlığı tanınmadı")

type LogRow struct {
	Last    int64  `json:"last"` // epoch, saniye
	First   int64  `json:"first"`
	Kind    string `json:"kind"`
	Count   int64  `json:"count"`
	Subject string `json:"subject"`
	Source  string `json:"source"`
	Detail  string `json:"detail"`
}

type ServerLogs struct {
	Read   int64            `json:"read"`   // okuma zamanı (epoch)
	Days   int64            `json:"days"`   // istenen süre
	Oldest int64            `json:"oldest"` // sunucunun günlüğündeki en eski kayıt; 0: bilinmiyor
	Cut    bool             `json:"cut"`    // bir sınır aşıldı, özet eksik
	Counts map[string]int64 `json:"counts"` // tür → olay sayısı
	Rows   []LogRow         `json:"rows"`
}

// LoadServerLogs: <state>/<pkg>/<server> altındaki en yeni özet. Dosya yoksa (nil, nil).
func LoadServerLogs(state, pkg, server string) (*ServerLogs, error) {
	if !validArgs(pkg, server, LogsFile) {
		return nil, ErrBadArgs
	}
	path, mtime, found := newestFile(state, pkg, server, LogsFile)
	if !found {
		return nil, nil
	}
	raw, ok := readCapped(path)
	if !ok {
		return nil, nil
	}
	out := &ServerLogs{Read: int64(mtime), Counts: map[string]int64{}, Rows: []LogRow{}}
	if len(raw) > maxBytes {
		raw, out.Cut = raw[:maxBytes], true
	}
	lines := strings.Split(pyDecode(raw), "\n")
	if strings.TrimRight(lines[0], "\r") != logsHeader {
		return nil, ErrLogHeader
	}
	for _, l := range lines[1:] {
		f := strings.Split(strings.TrimRight(l, "\r"), "\t")
		if len(f) != 7 || !numRe.MatchString(f[0]) || !numRe.MatchString(f[1]) || !numRe.MatchString(f[3]) {
			continue
		}
		num := func(s string) int64 { n, _ := strconv.ParseInt(s, 10, 64); return n }
		if f[2] == "meta" {
			if numRe.MatchString(f[6]) {
				switch v := num(f[6]); f[4] {
				case "gun":
					out.Days = v
				case "eski":
					out.Oldest = v
				case "kesildi":
					out.Cut = out.Cut || v != 0
				}
			}
			continue
		}
		if !contains(logKinds, f[2]) {
			continue
		}
		if len(out.Rows) == maxLogRows {
			out.Cut = true
			break
		}
		out.Counts[f[2]] += num(f[3])
		out.Rows = append(out.Rows, LogRow{Last: num(f[0]), First: num(f[1]), Kind: f[2], Count: num(f[3]), Subject: clean(f[4]), Source: clean(f[5]), Detail: clean(f[6])})
	}
	return out, nil
}
