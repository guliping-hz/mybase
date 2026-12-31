package mybase

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"time"
)

var (
	logBigMutex    sync.Mutex
	logCurFileName string
	logBigFile     *os.File

	logBigDir       string
	logBigPrefix    string
	logBigLimitSize int64         = 10 << 20
	logBigLimitDay  time.Duration = 3
)

func InitLogBigFile(isProd bool, dir, prefix string, limitSize int64, limitDay time.Duration) error {
	logBigMutex.Lock()
	defer logBigMutex.Unlock()

	logBigDir = dir + "/logbig"
	logBigPrefix = prefix
	logBigLimitSize = limitSize
	logBigLimitDay = limitDay

	if err := os.MkdirAll(logBigDir, 0744); err != nil {
		return err
	}

	return initLogBigFileLocked()
}

func initLogBigFile() error {
	logBigMutex.Lock()
	defer logBigMutex.Unlock()
	return initLogBigFileLocked()
}

func initLogBigFileLocked() error {
	entrys, err := os.ReadDir(logBigDir)
	if err != nil {
		return err
	}

	now := time.Now()
	cutoffDate := now.Add(-time.Hour * 24 * logBigLimitDay).Format(DateFmtDB)
	todayDate := now.Format(DateFmtDB)
	expFile, err := regexp.Compile("^" + regexp.QuoteMeta(logBigPrefix) + `-(\d{4}-\d{2}-\d{2})-(\d+)\.log$`)
	if err != nil {
		return err
	}

	maxSeq := int64(-1)
	var maxFileInfo os.FileInfo
	for i := range entrys {
		name := entrys[i].Name()
		finds := expFile.FindStringSubmatch(name)
		if finds == nil {
			continue
		}
		if finds[1] < cutoffDate {
			_ = os.Remove(filepath.Join(logBigDir, name))
			continue
		}
		if finds[1] != todayDate {
			continue
		}
		parsedSeq, err := strconv.ParseInt(finds[2], 10, 64)
		if err == nil && parsedSeq > maxSeq {
			maxSeq = parsedSeq
			maxFileInfo, _ = entrys[i].Info()
		}
	}

	seq := int64(0)
	if maxSeq >= 0 {
		seq = maxSeq
		if maxFileInfo != nil && maxFileInfo.Size() >= logBigLimitSize {
			seq++
		}
	}
	curFileName := fmt.Sprintf("%s-%s-%03d.log", logBigPrefix, todayDate, seq)
	if logBigFile == nil || logCurFileName != curFileName {
		newFile, err := os.OpenFile(filepath.Join(logBigDir, curFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
		if err != nil {
			return err
		}
		if logBigFile != nil {
			_ = logBigFile.Close()
		}
		logBigFile = newFile
		logCurFileName = curFileName
	}
	return nil
}

func CheckDayForLogBig() {
	_ = initLogBigFile()
}

// 内部不提供换行，需要自己换行。
func LogBig(format string, args ...any) {
	logBigMutex.Lock()
	defer logBigMutex.Unlock()
	if logBigFile == nil {
		return
	}

	if info, err := logBigFile.Stat(); err == nil && info.Size() >= logBigLimitSize {
		_ = logBigFile.Close()
		logBigFile = nil
		_ = initLogBigFileLocked()
	}
	if logBigFile == nil {
		return
	}
	_, _ = logBigFile.WriteString(time.Now().Format(TimeFmtLog2) + " ") //时间
	_, _ = fmt.Fprintf(logBigFile, format, args...)                     //写入内容
}
