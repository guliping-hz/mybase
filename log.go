package mybase

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
)

// Colors
const (
	Reset       = "\033[0m"
	Red         = "\033[31m"
	Green       = "\033[32m"
	Yellow      = "\033[33m"
	Blue        = "\033[34m"
	Magenta     = "\033[35m"
	Cyan        = "\033[36m"
	White       = "\033[37m"
	BlueBold    = "\033[34;1m"
	MagentaBold = "\033[35;1m"
	RedBold     = "\033[31;1m"
	YellowBold  = "\033[33;1m"

	Custom     = logrus.Level(1000)
	Custom2    = logrus.Level(1001)
	ChangeFile = 2000
)

const TimeFmtLog = "2006/01/02 15:04:05.000" //毫秒保留3位有效数字
const TimeFmtLog2 = "15:04:05.000"           //毫秒保留3位有效数字

type logLevelMsg struct {
	level logrus.Level
	msg   string
}

var (
	logMy                    = logrus.New()
	logDir                   = "./log"
	logName                  = "log"
	logOneFileLimit          = 100 << 20 //默认 100M
	logFile         *os.File = nil
	logSaveDay               = 365 * 24 * time.Hour //默认日志保存365天
	isProduct                = true

	logMu         sync.Mutex
	printHookOnce sync.Once
	chanLog       chan *logLevelMsg
	chanLogDone   chan struct{}
	ctxLog        context.Context
	ctxCancel     func()
)

func AddHook(hook logrus.Hook) {
	logMy.AddHook(hook)
}

type PrintHook struct {
}

// 过滤等级
func (imp *PrintHook) Levels() []logrus.Level {
	return []logrus.Level{logrus.DebugLevel, logrus.InfoLevel, logrus.WarnLevel,
		logrus.ErrorLevel, logrus.FatalLevel, logrus.PanicLevel, logrus.TraceLevel, Custom, Custom2}
}

// 打印
func (imp *PrintHook) Fire(entry *logrus.Entry) error {
	//fmt.Println(entry.Time.Date())
	//go time Format 必须使用这个时间 2006-01-02 15:04:05.000
	if entry.Logger.Out == os.Stderr { //如果输出还没有到其他地方，那么我们就不用再打印一遍
		return nil
	}

	if strings.HasSuffix(entry.Message, "\n") {
		entry.Message = entry.Message[0 : len(entry.Message)-1]
	}

	color := Reset
	switch entry.Level {
	case logrus.PanicLevel, logrus.FatalLevel, logrus.ErrorLevel, Custom2:
		color = Red
	case logrus.WarnLevel, Custom:
		color = Yellow
	case logrus.InfoLevel:
		color = Green
	case logrus.DebugLevel:
		color = ""
	case logrus.TraceLevel:
		color = Magenta
	}

	if entry.Level == Custom || entry.Level == Custom2 {
		fmt.Printf("%s\n", entry.Message)
	} else {
		if len(entry.Data) != 0 {
			fmt.Printf("%s[%s]%s %s,%s%s\n", color, entry.Level, entry.Time.Format(TimeFmtLog2), entry.Message, entry.Data, Reset)
		} else {
			fmt.Printf("%s[%s]%s %s%s\n", color, entry.Level, entry.Time.Format(TimeFmtLog2), entry.Message, Reset)
		}
	}

	return nil
}

/*
*
@duration 日志时间保留最近多少天的。
*/
func initLogFile() error {
	now := time.Now()
	logFilePath := fmt.Sprintf("%s/%s-%s.log", logDir, logName, now.Format(DateFmtDB))
	remFilePath := fmt.Sprintf("%s/%s-%s.log", logDir, logName, now.Add(-logSaveDay).Format(DateFmtDB))
	_ = os.Remove(remFilePath)

	logFileHere, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		logMy.Errorf("创建/打开日志文件[%s]失败: err=%s\n", logFilePath, err)
		return err
	}

	oldFile := logFile
	logFile = logFileHere
	logMy.Out = logFileHere
	if oldFile != nil {
		_ = oldFile.Close()
	}
	return nil
}

func dispatchLogMsg(l *logLevelMsg) {
	switch l.level {
	case logrus.PanicLevel:
		logMy.Panicln(l.msg)
	case logrus.FatalLevel:
		logMy.Fatalln(l.msg)
	case logrus.ErrorLevel, Custom2:
		logMy.Errorln(l.msg)
	case logrus.WarnLevel:
		logMy.Warnln(l.msg)
	case logrus.InfoLevel:
		logMy.Infoln(l.msg)
	case logrus.DebugLevel:
		logMy.Debugln(l.msg)
	case logrus.TraceLevel:
		logMy.Traceln(l.msg)
	case Custom: //自定义统一为warning
		logMy.Warnln(l.msg)
	case ChangeFile:
		_ = initLogFile()
	}
}

/*
*
@day 保留多少天的日志
*/
func initLogDir(dir, fileName string, day int) error {
	logMu.Lock()
	defer logMu.Unlock()

	logDir = dir + "/log"
	logName = fileName
	logSaveDay = time.Duration(day) * 24 * time.Hour

	if err := os.MkdirAll(logDir /*os.ModeDir*/, 0744); err != nil {
		return err
	}
	if ctxCancel != nil {
		return initLogFile()
	}

	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan *logLevelMsg, 1024)
	doneCh := make(chan struct{})
	ctxLog = ctx
	ctxCancel = cancel
	chanLog = ch
	chanLogDone = doneCh

	err := initLogFile()
	go func() {
		defer close(doneCh)
		for {
			select {
			case l := <-ch:
				dispatchLogMsg(l)
			case <-ctx.Done():
				for {
					select {
					case l := <-ch:
						dispatchLogMsg(l)
					default:
						logMu.Lock()
						if logFile != nil {
							_ = logFile.Close()
							logFile = nil
						}
						logMy.Out = os.Stderr
						logMu.Unlock()
						return
					}
				}
			}
		}
	}()
	return err
}

func InitLogModule(dir, fileName string, day int, isInProduct bool, debugLv logrus.Level) error {
	// do something here to set environment depending on an environment variable
	// or command-line flag
	isProduct = isInProduct
	if isInProduct {
		//logMy.Formatter = &logrus.JSONFormatter{
		//	TimestampFormat: TimeFmtLog,
		//} //为了方便使用Logstash
		logMy.Formatter = &logrus.TextFormatter{
			TimestampFormat: TimeFmtLog2,
		}
		logMy.SetLevel(logrus.InfoLevel)
	} else {
		logMy.Formatter = &logrus.TextFormatter{
			TimestampFormat: TimeFmtLog2,
		}
		//logMy.SetLevel(logrus.TraceLevel)
		logMy.SetLevel(debugLv)
	}

	InitNoFile()
	return initLogDir(dir, fileName, day)
}

// 关闭日志
func CloseLogCtx() {
	logMu.Lock()
	cancel := ctxCancel
	doneCh := chanLogDone
	ctxCancel = nil
	ctxLog = nil
	chanLog = nil
	chanLogDone = nil
	logMu.Unlock()

	if cancel != nil {
		cancel()
	}
	if doneCh != nil {
		<-doneCh
	}
}

func InitNoFile() {
	//添加监听Hook（防止重复注册）
	printHookOnce.Do(func() {
		logMy.Hooks.Add(new(PrintHook))
	})
}

func CheckDay() {
	logMu.Lock()
	ctx := ctxLog
	ch := chanLog
	logMu.Unlock()
	if ctx == nil || ch == nil {
		return
	}
	select {
	case ch <- &logLevelMsg{level: ChangeFile}:
	case <-ctx.Done():
	}
}

func wrapFormat(format, file string, line int) string {
	formatNew := fmt.Sprintf("%s:%d %s", file, line, format)
	return formatNew
}

func toLog(lv logrus.Level, msg string) {
	logMu.Lock()
	ctx := ctxLog
	ch := chanLog
	logMu.Unlock()
	if ctx == nil || ch == nil {
		return
	}

	select {
	case ch <- &logLevelMsg{level: lv, msg: msg}:
	case <-ctx.Done():
	}
}

func D(format string, args ...any) {
	//0的话获取的是129行调用，我们要获取外层调用的位置
	if isProduct {
		return
	}

	_, file, line, ok := runtime.Caller(1)
	if ok {
		toLog(logrus.DebugLevel, fmt.Sprintf(wrapFormat(format, file, line), args...))
	}
}

func I(format string, args ...any) {
	//0的话获取的是129行调用，我们要获取外层调用的位置
	_, file, line, ok := runtime.Caller(1)
	if ok {
		toLog(logrus.InfoLevel, fmt.Sprintf(wrapFormat(format, file, line), args...))
	}
}

func W(format string, args ...any) {
	//0的话获取的是129行调用，我们要获取外层调用的位置
	_, file, line, ok := runtime.Caller(1)
	if ok {
		toLog(logrus.WarnLevel, fmt.Sprintf(wrapFormat(format, file, line), args...))
	}
}

func E(format string, args ...any) {
	//0的话获取的是129行调用，我们要获取外层调用的位置
	_, file, line, ok := runtime.Caller(1) //funcName
	//fmt.Println("Func Name=" + runtime.FuncForPC(funcName).Name())
	if ok {
		toLog(logrus.ErrorLevel, fmt.Sprintf(wrapFormat(format, file, line), args...))
	}
}

func P(format string, args ...any) {
	if isProduct {
		return
	}

	//0的话获取的是129行调用，我们要获取外层调用的位置
	_, file, line, ok := runtime.Caller(1) //funcName
	//fmt.Println("Func Name=" + runtime.FuncForPC(funcName).Name())
	if ok {
		toLog(logrus.PanicLevel, fmt.Sprintf(wrapFormat(format, file, line), args...))
	}
}

// 用于追踪定位
func T(format string, args ...any) {
	stack := debug.Stack()
	_, file, line, ok := runtime.Caller(1)
	if ok {
		toLog(logrus.WarnLevel, fmt.Sprintf(wrapFormat(format, file, line), args...)+"\n\n\nstack="+string(stack))
	}
}

// 自定义打印，兼容其他依赖
func C(p []byte) {
	toLog(Custom, string(p))
}

func C2(lv logrus.Level, p []byte) {
	toLog(lv, string(p))
}

type LogWriter struct {
}

func (w *LogWriter) Write(p []byte) (n int, err error) {
	toLog(Custom, string(p))
	return len(p), nil
}

type LogWriterError struct {
}

func (w *LogWriterError) Write(p []byte) (n int, err error) {
	toLog(Custom2, string(p))
	return len(p), nil
}
